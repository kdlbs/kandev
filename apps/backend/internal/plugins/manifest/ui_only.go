package manifest

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"reflect"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

const UIOnlyKind = "ui-only"

var uiBundlePath = regexp.MustCompile(`^/ui/[A-Za-z0-9_-]{1,252}[.]js$`)

var deviceBundlePath = regexp.MustCompile(`(?i)^/ui/(con|prn|aux|nul|com[1-9]|lpt[1-9])[.]js$`)

func checkPackageKind(root *yaml.Node, decoder *yaml.Decoder) error {
	if root.Kind != yaml.MappingNode {
		return nil
	}
	var fields map[string]yaml.Node
	if err := root.Decode(&fields); err != nil {
		return err
	}
	kind, ok := fields["package_kind"]
	if !ok {
		return nil
	}
	if kind.Value != UIOnlyKind {
		return errors.New("invalid package_kind")
	}
	for _, key := range []string{"id", "version", "display_name", "api_version", "min_kandev_version", "ui"} {
		if _, ok := fields[key]; !ok {
			return fmt.Errorf("missing UI-only field %q", key)
		}
	}
	if err := decoder.Decode(new(yaml.Node)); err != io.EOF {
		return errors.New("expected a single UI-only manifest")
	}
	return checkUIOnlyFields(root)
}

func checkUIOnlyFields(root *yaml.Node) error {
	const descriptionField = "description"
	for i := 0; i < len(root.Content); i += 2 {
		k, v := root.Content[i], root.Content[i+1]
		if !stringScalar(k) {
			return errors.New("invalid UI-only key")
		}
		switch k.Value {
		case "ui":
			if err := checkUISection(v); err != nil {
				return err
			}
		case "api_version":
			if v.Kind != yaml.ScalarNode || v.ShortTag() != "!!int" || v.Value != "2" {
				return errors.New("UI-only requires api_version 2")
			}
		case "package_kind", "id", "version", "display_name", "min_kandev_version", descriptionField, "author", "repo_url":
			if !stringScalar(v) {
				return fmt.Errorf("invalid UI-only %s", k.Value)
			}
		default:
			return fmt.Errorf("unsupported UI-only field %q", k.Value)
		}
	}
	return nil
}

func stringScalar(n *yaml.Node) bool { return n.Kind == yaml.ScalarNode && n.ShortTag() == "!!str" }

func checkUISection(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode || len(n.Content) != 2 || !stringScalar(n.Content[0]) || n.Content[0].Value != "bundle" || !stringScalar(n.Content[1]) {
		return errors.New("UI-only requires exactly ui.bundle")
	}
	return nil
}

// ValidateUIOnly checks the portable profile independently of registration.
func (m *Manifest) ValidateUIOnly(floor string) error {
	allowed := Manifest{
		PackageKind: UIOnlyKind, APIVersion: 2,
		ID: m.ID, Version: m.Version, DisplayName: m.DisplayName,
		Description: m.Description, Author: m.Author, RepoURL: m.RepoURL,
		MinKandevVersion: m.MinKandevVersion,
		UI:               UISection{Bundle: m.UI.Bundle},
	}
	if !reflect.DeepEqual(*m, allowed) {
		return errors.New("invalid UI-only declarations")
	}
	if err := errors.Join(m.validateIdentity()...); err != nil {
		return err
	}
	if strings.TrimSpace(m.DisplayName) == "" || !uiBundlePath.MatchString(m.UI.Bundle) || deviceBundlePath.MatchString(m.UI.Bundle) {
		return errors.New("invalid UI-only name or bundle")
	}
	if m.RepoURL != "" {
		u, err := url.Parse(m.RepoURL)
		if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
			return errors.New("invalid UI-only repo_url")
		}
	}
	return m.validateUIOnlyVersions(floor)
}
