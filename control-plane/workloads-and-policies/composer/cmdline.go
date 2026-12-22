/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package composer

import (
	"fmt"

	"golang.org/x/exp/utf8string"
)

type StateEnum int

const (
	StateStart StateEnum = iota
	StateArg
	StateQuotes
)

// ParseCommandLine based on: https://newbedev.com/parse-a-command-line-string-into-flags-and-arguments-in-golang
// this function splits a string based on unix shell rules
// if no values found, return nil cause that's how k8s expects it
func ParseCommandLine(origin string) ([]string, error) {
	command := utf8string.NewString(origin)
	var args []string

	state := StateStart

	current := ""
	quote := ""
	escapeNext := false

	for i := 0; i < command.RuneCount(); i++ {
		c := command.At(i)

		if escapeNext {
			escapeNext = false
			if c == '\n' {
				continue
			}
			current += string(c)
			if state == StateStart {
				state = StateArg
			}
			continue
		}

		if c == '\\' {
			// Single quotes preserve every backslash. In double quotes, only
			// shell-special characters can be escaped.
			if state == StateQuotes && quote == "'" {
				current += string(c)
				continue
			}
			if state == StateQuotes && (i+1 == command.RuneCount() || !isDoubleQuoteEscape(command.At(i+1))) {
				current += string(c)
				continue
			}
			escapeNext = true
			continue
		}

		if state == StateQuotes {
			if string(c) != quote {
				current += string(c)
			} else {
				args = append(args, current)
				current = ""
				state = StateStart
			}
			continue
		}

		if c == '"' || c == '\'' {
			state = StateQuotes
			quote = string(c)
			continue
		}

		if state == StateArg {
			if c == ' ' || c == '\t' {
				args = append(args, current)
				current = ""
				state = StateStart
			} else {
				current += string(c)
			}
			continue
		}

		if c != ' ' && c != '\t' {
			state = StateArg
			current += string(c)
		}
	}

	if state == StateQuotes {
		return []string{}, fmt.Errorf("unclosed quote in command line: %s", command)
	}

	if current != "" {
		args = append(args, current)
	}

	if len(args) == 0 {
		return nil, nil
	}

	return args, nil
}

func isDoubleQuoteEscape(c rune) bool {
	return c == '$' || c == '`' || c == '"' || c == '\\' || c == '\n'
}
