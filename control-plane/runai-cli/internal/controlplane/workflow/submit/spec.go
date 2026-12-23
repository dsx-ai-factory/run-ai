/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package submit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"time"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

func readSpec(manifestPath string) (json.RawMessage, error) {
	yamlData, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("read workflow spec %q: %w", manifestPath, err)
	}

	spec, err := decodeSpec(yamlData)
	if err != nil {
		return nil, fmt.Errorf("parse workflow spec %q: %w", manifestPath, err)
	}
	return spec, nil
}

func decodeSpec(yamlData []byte) (json.RawMessage, error) {
	if utf8.Valid(yamlData) && json.Valid(yamlData) {
		return yamlData, nil
	}

	decoder := yaml.NewDecoder(bytes.NewReader(yamlData))
	var spec any
	switch err := decoder.Decode(&spec); {
	case errors.Is(err, io.EOF):
		return nil, errors.New("workflow spec contains no YAML document")
	case err != nil:
		return nil, err
	}

	switch err := decoder.Decode(new(yaml.Node)); {
	case err == nil:
		return nil, errors.New("workflow spec contains multiple YAML documents. Provide exactly one")
	case !errors.Is(err, io.EOF):
		return nil, err
	}

	spec, err := jsonCompatibleValue(spec, "spec")
	if err != nil {
		return nil, err
	}
	return json.Marshal(spec)
}

// Preserve YAML value types in JSON and reject values that cannot be represented.
func jsonCompatibleValue(value any, path string) (any, error) {
	switch value := value.(type) {
	case map[string]any:
		for name, field := range value {
			if !utf8.ValidString(name) {
				return nil, fmt.Errorf("invalid UTF-8 in a field name at %q", path)
			}
			converted, err := jsonCompatibleValue(field, path+"."+name)
			if err != nil {
				return nil, err
			}
			value[name] = converted
		}
	case []any:
		for index, item := range value {
			converted, err := jsonCompatibleValue(item, fmt.Sprintf("%s[%d]", path, index))
			if err != nil {
				return nil, err
			}
			value[index] = converted
		}
	case float64:
		// JSON marshaling otherwise writes an integral float as an integer token.
		if math.Trunc(value) == value && !math.IsInf(value, 0) {
			return json.Number(strconv.FormatFloat(value, 'e', -1, 64)), nil
		}
	case time.Time:
		return nil, fmt.Errorf("field %q is a YAML timestamp. Use a quoted string", path)
	case string:
		if !utf8.ValidString(value) {
			return nil, fmt.Errorf("invalid UTF-8 in field %q", path)
		}
	}
	return value, nil
}
