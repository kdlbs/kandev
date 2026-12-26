package reposync

import "context"

// SourceFile is one file fetched from a sync source repository. Path is the
// file's path within the repository, matching the built-in providers' entry
// paths. TooLarge marks a file the fetcher could not read into memory
// because it exceeds the fetch size cap; Content is then empty and each
// consumer applies its own size policy.
type SourceFile struct {
	Path     string
	Content  []byte
	TooLarge bool
}

// PluginSourceFetch fetches a plugin-contributed source's definition files
// over Git. Implementations shallow-clone src.GitRemote at src.Branch
// (refreshing a per-source cached clone), read src.Path from the checkout,
// and return the files sorted by path. The Git credential is resolved inside
// the implementation from the workspace's connection through the contributing
// plugin and is never persisted, logged, or placed in the remote URL.
type PluginSourceFetch func(ctx context.Context, src Source) ([]SourceFile, error)
