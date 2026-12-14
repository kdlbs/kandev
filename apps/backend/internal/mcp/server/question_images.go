package mcp

import (
	"encoding/json"
	"fmt"

	"github.com/kdlbs/kandev/apps/backend/internal/clarification/protocol"
)

// imageIDSchemaPattern mirrors the protocol's image ID rule for agent-facing schemas.
const imageIDSchemaPattern = `^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`

func buildOperatorQuestionSchemaItem() map[string]any {
	schema := buildQuestionSchemaItem()
	props := schema[propsKey].(map[string]any)
	props["images"] = buildQuestionImageSchema(protocol.MaxQuestionImageReferences)
	props["image_groups"] = buildQuestionImageGroupSchema()
	option := props[optionsArg].(map[string]any)["items"].(map[string]any)
	option[propsKey].(map[string]any)["images"] = buildQuestionImageSchema(protocol.MaxChoiceImages)
	return schema
}

func buildQuestionImageSchema(maxItems int) map[string]any {
	return map[string]any{
		typeKey: "array", "maxItems": maxItems,
		"items": map[string]any{typeKey: objType, "additionalProperties": false, reqKey: []string{"id", "path", "alt"}, propsKey: map[string]any{
			"id":    map[string]any{typeKey: stringType, "pattern": imageIDSchemaPattern},
			"path":  map[string]any{typeKey: stringType, "minLength": 1},
			"repo":  map[string]any{typeKey: stringType},
			"alt":   map[string]any{typeKey: stringType, "minLength": 1, "maxLength": 300},
			"label": map[string]any{typeKey: stringType, "pattern": protocol.ImageLabelPattern},
		}},
	}
}

func questionImageSchemaDescription() string {
	return fmt.Sprintf("Each question needs a prompt and 2-6 labeled, described options. "+
		"Use PNG or JPEG paths up to 4096 UTF-8 bytes. Preview limits are %d image per choice, %d references per question including choices, and %d distinct IDs per bundle. "+
		"Reuse an ID only with the same path, repo, and alt. Omit repo for paths relative to the source session workspace root. "+
		"For a child repository, set repo to its workspace-relative path. Resolve path inside that repository. "+
		"For compatibility, repo can name the workspace folder when the workspace is a repository and no child has that name. "+
		"Use alt to describe the image. Optional one-word labels such as before or after must be unique per question. Use image_groups for paired or single previews.",
		protocol.MaxChoiceImages, protocol.MaxQuestionImageReferences, protocol.MaxBundleImages)
}

func buildQuestionImageGroupSchema() map[string]any {
	return map[string]any{
		typeKey: "array", "maxItems": protocol.MaxQuestionImageReferences,
		descriptionArg: "Order groups by review sequence. A pair has exactly 2 distinct IDs, baseline first. A single has one ID. Use each ID once. Ungrouped images follow as single previews.",
		"items": map[string]any{typeKey: objType, "additionalProperties": false, reqKey: []string{"kind", "image_ids"}, propsKey: map[string]any{
			"kind": map[string]any{typeKey: stringType, "enum": []string{string(protocol.ImageGroupPair), string(protocol.ImageGroupSingle)}},
			"image_ids": map[string]any{typeKey: "array", "minItems": 1, "maxItems": 2,
				"items": map[string]any{typeKey: stringType, "pattern": imageIDSchemaPattern}},
		}},
	}
}

// validateQuestionImagePayloads decodes each question on its own so a decode
// error names the question it came from.
func validateQuestionImagePayloads(questions []map[string]interface{}) error {
	typed := make([]protocol.Question, len(questions))
	for index, question := range questions {
		data, err := json.Marshal(question)
		if err != nil {
			return err
		}
		if err = json.Unmarshal(data, &typed[index]); err != nil {
			id, _ := question["id"].(string)
			return fmt.Errorf("%s: %w", protocol.QuestionLabel(index, id), err)
		}
	}
	return protocol.ValidateQuestionBundleImages(typed)
}
