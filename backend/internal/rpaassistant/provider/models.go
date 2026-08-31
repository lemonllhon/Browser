package provider

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

const maxModelIDBytes = 512

func ParseModelList(body []byte, currentModel, manualModel string) (ModelList, error) {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := decoder.Decode(&envelope); err != nil {
		return ModelList{}, newError(ErrorMalformedResponse, "Provider model list is malformed.", err)
	}
	if err := requireJSONEOF(decoder); err != nil {
		return ModelList{}, newError(ErrorMalformedResponse, "Provider model list contains trailing data.", err)
	}
	if len(envelope.Data) == 0 || bytes.Equal(bytes.TrimSpace(envelope.Data), []byte("null")) {
		return ModelList{}, newError(ErrorMalformedResponse, "Provider model list has no data array.", nil)
	}

	var entries []json.RawMessage
	if err := json.Unmarshal(envelope.Data, &entries); err != nil {
		return ModelList{}, newError(ErrorMalformedResponse, "Provider model data is not an array.", err)
	}
	models := make([]Model, 0, len(entries)+2)
	seen := make(map[string]struct{}, len(entries)+2)
	for _, entry := range entries {
		var value struct {
			ID      any `json:"id"`
			OwnedBy any `json:"owned_by"`
		}
		entryDecoder := json.NewDecoder(bytes.NewReader(entry))
		entryDecoder.UseNumber()
		if err := entryDecoder.Decode(&value); err != nil {
			continue
		}
		id, ok := value.ID.(string)
		id = strings.TrimSpace(id)
		if !ok || id == "" || len(id) > maxModelIDBytes {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		ownedBy, _ := value.OwnedBy.(string)
		seen[id] = struct{}{}
		models = append(models, Model{ID: id, OwnedBy: strings.TrimSpace(ownedBy), Available: true})
	}

	currentModel = normalizeModelID(currentModel)
	manualModel = normalizeModelID(manualModel)
	appendPreservedModel := func(id string, manual bool) {
		if id == "" {
			return
		}
		if _, exists := seen[id]; exists {
			if manual {
				for index := range models {
					if models[index].ID == id {
						models[index].Manual = true
						break
					}
				}
			}
			return
		}
		seen[id] = struct{}{}
		models = append(models, Model{ID: id, Available: false, Manual: manual})
	}
	appendPreservedModel(currentModel, false)
	appendPreservedModel(manualModel, true)

	selected := currentModel
	if selected == "" {
		selected = manualModel
	}
	return ModelList{Models: models, SelectedModel: selected}, nil
}

func normalizeModelID(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > maxModelIDBytes {
		return ""
	}
	return value
}

func requireJSONEOF(decoder *json.Decoder) error {
	var extra any
	err := decoder.Decode(&extra)
	if err == io.EOF {
		return nil
	}
	if err == nil {
		return fmt.Errorf("multiple JSON values")
	}
	return err
}
