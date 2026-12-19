package importer

import (
	"errors"
	"strings"

	"github.com/shravan-7/vaultly/internal/service"
)

// parseEnv reads a .env file the way `vaultly env` writes and reads one
// (apps/cli/internal/dotenv): NAME=value lines, # comments, an optional
// "export ", and 'single' or "double" quoted values that may span lines.
func parseEnv(content string, opts *Options) (Result, error) {
	vars, problems, err := envVars(content, opts.EnvMode == EnvAsVariables)
	if err != nil {
		return Result{}, err
	}
	switch opts.EnvMode {
	case EnvAsFile, "":
		label := oneLine(opts.Label, 128)
		if label == "" {
			label = "Imported .env"
		}
		if len(problems) > 0 {
			// The file is one secret: a line that isn't NAME=value would
			// break `vaultly env` later, so it's refused now.
			for i := range problems {
				problems[i].Label = label
			}
			return Result{Problems: problems}, nil
		}
		return Result{Rows: []service.ImportRow{{Row: 1, Input: service.SecretInput{
			Type: service.SecretTypeEnvFile, Label: label,
			Fields: service.SecretFields{fieldContent: content},
		}}}}, nil
	case EnvAsVariables:
		res := Result{Problems: problems}
		for i := range vars {
			v := &vars[i]
			if v.value == "" {
				res.Problems = append(res.Problems, service.ImportProblem{Row: v.line, Label: v.name, Reason: "the value is empty"})
				continue
			}
			res.Rows = append(res.Rows, service.ImportRow{Row: v.line, Input: service.SecretInput{
				Type: service.SecretTypeAPIKey, Label: v.name,
				Fields: service.SecretFields{"key": v.value},
			}})
		}
		return res, nil
	}
	return Result{}, fail("envMode must be file or variables")
}

var (
	errSingleQuote = errors.New("a ' is never closed")
	errDoubleQuote = errors.New(`a " is never closed`)
)

type envVar struct {
	line        int
	name, value string
}

// envVars reads every line it can; a line it can't is a problem, and
// reading goes on at the next one.
//
// perVariable counts each variable as a secret, so more than an import
// takes is an error. As one file there's one secret however many
// variables; only the problems are bounded, and past the bound the file
// is refused anyway.
func envVars(content string, perVariable bool) (vars []envVar, problems []service.ImportProblem, err error) {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		switch {
		case perVariable && len(vars)+len(problems) > service.MaxImportRows:
			return nil, nil, tooMany()
		case len(problems) > service.MaxImportRows:
			return vars, problems, nil
		}
		text := strings.TrimLeft(lines[i], " \t")
		if strings.TrimSpace(text) == "" || strings.HasPrefix(text, "#") {
			continue
		}
		text = strings.TrimPrefix(text, "export ")
		name, value, ok := strings.Cut(text, "=")
		name = strings.TrimSpace(name)
		if !ok || !validEnvName(name) {
			problems = append(problems, service.ImportProblem{Row: i + 1, Reason: "isn't NAME=value"})
			continue
		}
		v, used, err := envValue(strings.TrimLeft(value, " \t"), lines[i+1:])
		if err != nil {
			problems = append(problems, service.ImportProblem{Row: i + 1, Label: name, Reason: err.Error()})
			continue
		}
		vars = append(vars, envVar{line: i + 1, name: name, value: v})
		i += used
	}
	return vars, problems, nil
}

func validEnvName(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		if r != '_' && (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') && (i == 0 || r < '0' || r > '9') {
			return false
		}
	}
	return true
}

// envValue reads one value, and how many following lines it took.
func envValue(value string, following []string) (v string, used int, err error) {
	switch {
	case strings.HasPrefix(value, "'"):
		var parts []string
		line := value[1:]
		for {
			if end := strings.IndexByte(line, '\''); end >= 0 {
				return strings.Join(append(parts, line[:end]), "\n"), used, nil
			}
			parts = append(parts, line)
			if used == len(following) {
				return "", 0, errSingleQuote
			}
			line = following[used]
			used++
		}
	case strings.HasPrefix(value, `"`):
		part, more := envDoubleQuoted(value[1:])
		parts := []string{part}
		for more {
			if used == len(following) {
				return "", 0, errDoubleQuote
			}
			part, more = envDoubleQuoted(following[used])
			parts = append(parts, part)
			used++
		}
		return strings.Join(parts, "\n"), used, nil
	}
	if i := strings.Index(value, " #"); i >= 0 {
		value = value[:i]
	}
	return strings.TrimSpace(value), 0, nil
}

// envDoubleQuoted reads up to the closing quote; more reports that the
// value goes on to the next line.
func envDoubleQuoted(s string) (value string, more bool) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '"':
			return b.String(), false
		case c == '\\' && i+1 < len(s):
			i++
			switch s[i] {
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			default:
				b.WriteByte(s[i])
			}
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), true
}
