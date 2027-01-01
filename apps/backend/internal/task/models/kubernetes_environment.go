package models

import "errors"

var (
	ErrKubernetesEnvironmentNotFound = errors.New("kubernetes environment inventory not found")
	ErrKubernetesEnvironmentConflict = errors.New("kubernetes environment ownership or operation changed")
)

// KubernetesEnvironment owns physical resource inventory independently of a session.
// Metadata contains the admitted resource identity and workload snapshot. Sandbox
// inventory also records the create nonce, root and controller-child UIDs, and
// persistent claim inventory. An absent Sandbox root kind identifies legacy Pod
// inventory. Secrets are encrypted store references and must not be serialized
// in public responses.
type KubernetesEnvironment struct {
	EnvironmentID       string
	TaskID              string
	OwnershipGeneration int64
	Revision            int64
	OperationID         string
	StorageLayout       string
	Metadata            map[string]interface{}
	ControlSecretID     string
	BootstrapSecretID   string
}
