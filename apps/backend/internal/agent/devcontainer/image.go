package devcontainer

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
)

const (
	imageRepository = "kandev/devcontainer"
	nodeImage       = "docker.io/library/node:22-slim"
)

// runtimeLayer adds what the agent needs on top of the repository's image: git
// for the clone and Node.js for the ACP adapters. Both are kept if present.
//
// Node.js comes from the official image and needs glibc, hence the musl check.
const runtimeLayer = `USER root
COPY --from=` + nodeImage + ` /usr/local/bin/node /opt/kandev/node/bin/node
COPY --from=` + nodeImage + ` /usr/local/lib/node_modules /opt/kandev/node/lib/node_modules
RUN set -eu; \
  if ls /lib/ld-musl-* >/dev/null 2>&1; then \
    echo "kandev: images based on musl (Alpine) are not supported" >&2; exit 1; \
  fi; \
  if ! command -v git >/dev/null || ! command -v curl >/dev/null || [ ! -e /etc/ssl/certs ]; then \
    if command -v apt-get >/dev/null; then \
      apt-get update; apt-get install -y --no-install-recommends git curl ca-certificates; rm -rf /var/lib/apt/lists/*; \
    elif command -v dnf >/dev/null; then dnf install -y git curl ca-certificates; \
    else echo "kandev: the image needs git, curl and ca-certificates" >&2; exit 1; fi; \
  fi; \
  major=$(node -p 'process.versions.node.split(".")[0]' 2>/dev/null || echo 0); \
  if [ "$major" -lt 20 ] || ! command -v npx >/dev/null; then \
    ln -sf /opt/kandev/node/bin/node /usr/local/bin/node; \
    ln -sf /opt/kandev/node/lib/node_modules/npm/bin/npm-cli.js /usr/local/bin/npm; \
    ln -sf /opt/kandev/node/lib/node_modules/npm/bin/npx-cli.js /usr/local/bin/npx; \
  fi; \
  node --version; npx --version; git --version
WORKDIR ` + WorkspaceFolder + `
`

// BuildRequest is one image build with a complete context.
type BuildRequest struct {
	Tag        string
	Dockerfile string
	Target     string
	Args       map[string]string
	Context    io.Reader
	// Fresh ignores cached layers and asks the registry for newer base images.
	Fresh bool
}

// Builder is the part of a Docker daemon an image build needs.
type Builder interface {
	ImageExists(ctx context.Context, tag string) (bool, error)
	PullImage(ctx context.Context, image string) error
	BuildImageFromContext(ctx context.Context, req BuildRequest) (io.ReadCloser, error)
	BuildImage(ctx context.Context, dockerfile, tag string, buildArgs map[string]*string) (io.ReadCloser, error)
}

// EnsureImage returns the tag of the image for cfg, building it unless the
// daemon already has one for the same content. onLine receives build output.
//
// rebuild is an opaque marker the operator changes to request a new image, for
// example after a moving tag was updated. Each marker builds once per content.
func EnsureImage(
	ctx context.Context, builder Builder, source *Source, cfg *Config, rebuild string, onLine func(string),
) (string, error) {
	key, err := imageKey(ctx, source, cfg, rebuild)
	if err != nil {
		return "", err
	}
	tag := imageRepository + ":" + key
	exists, err := builder.ImageExists(ctx, tag)
	if err != nil {
		return "", fmt.Errorf("devcontainer: look up image: %w", err)
	}
	if exists {
		return tag, nil
	}
	if rebuild != "" {
		if err := pullImages(ctx, builder, cfg.Image, nodeImage); err != nil {
			return "", err
		}
	}
	base := cfg.Image
	if cfg.Build != nil {
		base = imageRepository + ":" + key + "-base"
		if err := buildRepositoryImage(ctx, builder, source, cfg.Build, base, rebuild != "", onLine); err != nil {
			return "", err
		}
	}
	output, err := builder.BuildImage(ctx, runtimeDockerfile(base, rebuild, cfg.ContainerEnv), tag, nil)
	if err != nil {
		return "", fmt.Errorf("devcontainer: add the agent runtime: %w", err)
	}
	if err := followBuild(output, onLine); err != nil {
		return "", fmt.Errorf("devcontainer: add the agent runtime: %w", err)
	}
	return tag, nil
}

func pullImages(ctx context.Context, builder Builder, images ...string) error {
	for _, image := range images {
		if image == "" {
			continue
		}
		if err := builder.PullImage(ctx, image); err != nil {
			return fmt.Errorf("devcontainer: refresh %s: %w", image, err)
		}
	}
	return nil
}

func buildRepositoryImage(
	ctx context.Context, builder Builder, source *Source, build *Build, tag string, fresh bool, onLine func(string),
) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	reader, writer := io.Pipe()
	dockerfile := build.Dockerfile
	if build.Context != "." {
		dockerfile = strings.TrimPrefix(dockerfile, build.Context+"/")
	}
	archived := make(chan error, 1)
	go func() {
		err := source.writeArchive(ctx, build.Context, dockerfile, writer)
		_ = writer.CloseWithError(err)
		archived <- err
	}()
	output, err := builder.BuildImageFromContext(ctx, BuildRequest{
		Tag: tag, Dockerfile: dockerfile, Target: build.Target, Args: build.Args, Context: reader, Fresh: fresh,
	})
	if err == nil {
		err = followBuild(output, onLine)
	}
	// The daemon may stop reading early; closing the pipe releases the archive.
	_ = reader.Close()
	archiveErr := <-archived
	if err != nil {
		if archiveErr != nil && !errors.Is(archiveErr, io.ErrClosedPipe) {
			err = errors.Join(err, archiveErr)
		}
		return fmt.Errorf("devcontainer: build %s: %w", build.Dockerfile, err)
	}
	return nil
}

// imageKey covers everything that determines the image's content. A moving tag
// such as "ubuntu:latest" is not resolved: the image stays until the
// configuration changes or the operator requests a rebuild.
func imageKey(ctx context.Context, source *Source, cfg *Config, rebuild string) (string, error) {
	parts := struct {
		Image, Runtime, Tree string
		Rebuild              string
		Build                *Build
		Env                  map[string]string
	}{Image: cfg.Image, Runtime: runtimeLayer, Rebuild: rebuild, Build: cfg.Build, Env: cfg.ContainerEnv}
	if cfg.Build != nil {
		tree, err := source.treeID(ctx, cfg.Build.Context)
		if err != nil {
			return "", err
		}
		parts.Tree = tree
	}
	encoded, err := json.Marshal(parts) // map keys are sorted
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])[:24], nil
}

func runtimeDockerfile(base, rebuild string, env map[string]string) string {
	names := make([]string, 0, len(env))
	for name := range env {
		names = append(names, name)
	}
	sort.Strings(names)
	var file strings.Builder
	file.WriteString("FROM " + base + "\n")
	if rebuild != "" { // a changed label keeps the daemon from reusing the layers below
		fmt.Fprintf(&file, "LABEL dev.kandev.rebuild=%x\n", sha256.Sum256([]byte(rebuild)))
	}
	file.WriteString(runtimeLayer)
	escape := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`)
	for _, name := range names {
		file.WriteString("ENV " + name + `="` + escape.Replace(env[name]) + "\"\n")
	}
	return file.String()
}

// followBuild reads a build to its end. The daemon answers 200 before the build
// runs, so a failure only appears as a message in the stream.
func followBuild(output io.ReadCloser, onLine func(string)) error {
	defer func() { _ = output.Close() }()
	decoder := json.NewDecoder(bufio.NewReader(output))
	for {
		var message struct {
			Stream string `json:"stream"`
			Status string `json:"status"`
			Error  string `json:"error"`
		}
		if err := decoder.Decode(&message); errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return fmt.Errorf("read build output: %w", err)
		}
		if message.Error != "" {
			return errors.New(message.Error)
		}
		if line := strings.TrimSpace(message.Stream); line != "" && onLine != nil {
			onLine(line)
		}
	}
}
