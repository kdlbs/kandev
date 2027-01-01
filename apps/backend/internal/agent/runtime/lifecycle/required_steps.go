package lifecycle

import (
	"strings"
)

func RequiredPrepareScript(executorType string) string {
	return strings.ReplaceAll(DefaultPrepareScript(executorType), "{{repository.setup_script}}", "")
}

func requiredPrepareRequest(req *ExecutorCreateRequest, executorType string) *ExecutorCreateRequest {
	if req == nil {
		return nil
	}
	copyReq := *req
	copyReq.Metadata = make(map[string]interface{}, len(req.Metadata)+1)
	for key, value := range req.Metadata {
		copyReq.Metadata[key] = value
	}
	copyReq.Metadata[MetadataKeySetupScript] = RequiredPrepareScript(executorType)
	copyReq.Metadata[MetadataKeyRepoSetupScript] = ""
	return &copyReq
}

func (r *SpritesExecutor) resolveRequiredPrepareScript(req *ExecutorCreateRequest) (string, error) {
	return r.resolvePrepareScript(requiredPrepareRequest(req, "sprites"))
}

func (r *SSHExecutor) resolveRequiredPrepareScript(
	req *ExecutorCreateRequest,
	workspacePath string,
	agentctlBin string,
	windows bool,
) (string, error) {
	requiredReq := requiredPrepareRequest(req, executorTypeSSH)
	if requiredReq == nil {
		return "", nil
	}
	if windows {
		return r.resolveWindowsPrepareScript(requiredReq, workspacePath)
	}
	return r.resolvePrepareScript(requiredReq, workspacePath, agentctlBin)
}

func (r *KubernetesExecutor) resolveRequiredPrepareScript(req *ExecutorCreateRequest) (string, error) {
	return kubernetesPrepareScript(requiredPrepareRequest(req, "k8s"))
}

func resolveDockerRequiredPrepareScript(req *ExecutorCreateRequest, executorType string) (string, error) {
	if req != nil {
		if configured, ok := req.Metadata[MetadataKeyRepositoryConfigured].(bool); ok && !configured {
			return boolStringTrue, nil
		}
	}
	return resolveDockerPrepareScriptWithCheckoutReuse(requiredPrepareRequest(req, executorType), executorType, true)
}
