package matrix

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// isAccessibleEnv reports whether env requests accessible line-oriented mode via a truthy
// ACCESSIBLE variable or TERM=dumb.
func isAccessibleEnv(env []string) bool {
	lookup := envLookup(env)
	if v := strings.ToLower(strings.TrimSpace(lookup("ACCESSIBLE"))); v != "" &&
		v != "0" && v != "false" && v != "no" && v != "off" {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(lookup("TERM")), "dumb")
}

func (f *Form) runAccessible(ctx context.Context, in io.Reader, out io.Writer) error {
	if in == nil {
		in = os.Stdin
	}
	if out == nil {
		out = os.Stdout
	}
	br := bufio.NewReader(in)

	if f.title != "" {
		if _, err := fmt.Fprintf(out, "%s\n\n", f.title); err != nil {
			return err
		}
	}

	for _, g := range f.groups {
		if err := ctx.Err(); err != nil {
			return err
		}
		if g.isHidden() {
			continue
		}
		if g.title != "" {
			if _, err := fmt.Fprintln(out, g.title); err != nil {
				return err
			}
		}
		if g.description != "" {
			if _, err := fmt.Fprintln(out, g.description); err != nil {
				return err
			}
		}
		for _, field := range g.fields {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := field.runAccessible(br, out); err != nil {
				return err
			}
		}
	}
	return nil
}

func readAccessibleLine(r *bufio.Reader) (string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		if errors.Is(err, io.EOF) && len(line) > 0 {
			return strings.TrimRight(line, "\r\n"), nil
		}
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func printAccessibleHeader(w io.Writer, meta fieldMeta) error {
	if title := meta.resolvedTitle(); title != "" {
		if _, err := fmt.Fprintln(w, title); err != nil {
			return err
		}
	}
	if desc := meta.resolvedDesc(); desc != "" {
		if _, err := fmt.Fprintln(w, desc); err != nil {
			return err
		}
	}
	return nil
}

func (f *FieldInput) runAccessible(r *bufio.Reader, w io.Writer) error {
	ptr := f.valuePtr()
	if err := printAccessibleHeader(w, f.meta); err != nil {
		return err
	}
	for {
		if *ptr != "" && !f.password && !f.echoNone {
			if _, err := fmt.Fprintf(w, "[%s]> ", *ptr); err != nil {
				return err
			}
		} else {
			if _, err := fmt.Fprint(w, "> "); err != nil {
				return err
			}
		}
		line, err := readAccessibleLine(r)
		if err != nil {
			return err
		}
		candidate := line
		if candidate == "" && *ptr != "" {
			candidate = *ptr
		}
		if f.charLimit > 0 && len(splitGraphemes(candidate)) > f.charLimit {
			if _, wErr := fmt.Fprintf(w, "Error: must be at most %d character(s)\n", f.charLimit); wErr != nil {
				return wErr
			}
			continue
		}
		if f.validate != nil {
			if vErr := f.validate(candidate); vErr != nil {
				if _, wErr := fmt.Fprintf(w, "Error: %v\n", vErr); wErr != nil {
					return wErr
				}
				continue
			}
		}
		*ptr = candidate
		return nil
	}
}

func (f *FieldText) runAccessible(r *bufio.Reader, w io.Writer) error {
	ptr := f.valuePtr()
	if err := printAccessibleHeader(w, f.meta); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(w, "(enter text; finish with '.' on its own line)"); err != nil {
		return err
	}
	for {
		var lines []string
		eof := false
		for {
			line, err := readAccessibleLine(r)
			if err != nil {
				if errors.Is(err, io.EOF) {
					eof = true
					break
				}
				return err
			}
			if line == "." {
				break
			}
			lines = append(lines, line)
		}
		candidate := strings.Join(lines, "\n")
		if f.maxLines > 0 && len(lines) > f.maxLines {
			if _, wErr := fmt.Fprintf(w, "Error: must be at most %d line(s)\n", f.maxLines); wErr != nil {
				return wErr
			}
			if eof {
				return fmt.Errorf("must be at most %d line(s)", f.maxLines)
			}
			continue
		}
		if f.charLimit > 0 && len(splitGraphemes(candidate)) > f.charLimit {
			if _, wErr := fmt.Fprintf(w, "Error: must be at most %d character(s)\n", f.charLimit); wErr != nil {
				return wErr
			}
			if eof {
				return fmt.Errorf("must be at most %d character(s)", f.charLimit)
			}
			continue
		}
		if f.validate != nil {
			if vErr := f.validate(candidate); vErr != nil {
				if _, wErr := fmt.Fprintf(w, "Error: %v\n", vErr); wErr != nil {
					return wErr
				}
				if eof {
					return vErr
				}
				continue
			}
		}
		*ptr = candidate
		return nil
	}
}

func (f *FieldSelect[T]) runAccessible(r *bufio.Reader, w io.Writer) error {
	ptr := f.valuePtr()
	opts := f.resolvedOptions()
	if err := printAccessibleHeader(w, f.meta); err != nil {
		return err
	}
	if len(opts) == 0 {
		return f.ValidateValue()
	}

	defaultIdx := -1
	for i, opt := range opts {
		marker := " "
		if opt.Value == *ptr && !opt.Disabled {
			defaultIdx = i
			marker = "*"
		}
		suffix := ""
		if opt.Disabled {
			suffix = " (disabled)"
		}
		if _, err := fmt.Fprintf(w, "%s %d. %s%s\n", marker, i+1, opt.Label, suffix); err != nil {
			return err
		}
	}

	for {
		var err error
		if defaultIdx >= 0 {
			_, err = fmt.Fprintf(w, "Enter a number (1-%d) [%d]: ", len(opts), defaultIdx+1)
		} else {
			_, err = fmt.Fprintf(w, "Enter a number (1-%d): ", len(opts))
		}
		if err != nil {
			return err
		}
		line, rErr := readAccessibleLine(r)
		if rErr != nil {
			return rErr
		}
		raw := strings.TrimSpace(line)
		var chosenIdx int
		if raw == "" && defaultIdx >= 0 {
			chosenIdx = defaultIdx
		} else {
			n, convErr := strconv.Atoi(raw)
			if convErr != nil || n < 1 || n > len(opts) {
				if _, wErr := fmt.Fprintf(w, "Error: enter a number between 1 and %d\n", len(opts)); wErr != nil {
					return wErr
				}
				continue
			}
			chosenIdx = n - 1
			if opts[chosenIdx].Disabled {
				if _, wErr := fmt.Fprintf(w, "Error: option %d is disabled\n", n); wErr != nil {
					return wErr
				}
				continue
			}
		}
		chosen := opts[chosenIdx].Value
		if f.validate != nil {
			if vErr := f.validate(chosen); vErr != nil {
				if _, wErr := fmt.Fprintf(w, "Error: %v\n", vErr); wErr != nil {
					return wErr
				}
				continue
			}
		}
		*ptr = chosen
		return nil
	}
}

func (f *FieldMultiSelect[T]) runAccessible(r *bufio.Reader, w io.Writer) error {
	ptr := f.valuePtr()
	opts := f.resolvedOptions()
	if err := printAccessibleHeader(w, f.meta); err != nil {
		return err
	}
	if len(opts) == 0 {
		return f.ValidateValue()
	}

	cur := *ptr
	for i, opt := range opts {
		box := "[ ]"
		if slices.Contains(cur, opt.Value) {
			box = "[x]"
		}
		suffix := ""
		if opt.Disabled {
			suffix = " (disabled)"
		}
		if _, err := fmt.Fprintf(w, "  %d. %s %s%s\n", i+1, box, opt.Label, suffix); err != nil {
			return err
		}
	}

	for {
		var err error
		switch {
		case f.minSelect > 0 && f.limit > 0:
			_, err = fmt.Fprintf(w, "Enter comma-separated numbers (1-%d, %d-%d items): ", len(opts), f.minSelect, f.limit)
		case f.limit > 0:
			_, err = fmt.Fprintf(w, "Enter comma-separated numbers (1-%d, max %d): ", len(opts), f.limit)
		case f.minSelect > 0:
			_, err = fmt.Fprintf(w, "Enter comma-separated numbers (1-%d, min %d): ", len(opts), f.minSelect)
		default:
			_, err = fmt.Fprintf(w, "Enter comma-separated numbers (1-%d): ", len(opts))
		}
		if err != nil {
			return err
		}
		line, rErr := readAccessibleLine(r)
		if rErr != nil {
			return rErr
		}
		raw := strings.TrimSpace(line)
		var picked []T
		if raw != "" {
			parts := strings.Split(raw, ",")
			seen := make(map[int]bool, len(parts))
			bad := false
			for _, part := range parts {
				tok := strings.TrimSpace(part)
				n, convErr := strconv.Atoi(tok)
				if convErr != nil || n < 1 || n > len(opts) {
					if _, wErr := fmt.Fprintf(w, "Error: invalid choice %q (use numbers 1-%d)\n", tok, len(opts)); wErr != nil {
						return wErr
					}
					bad = true
					break
				}
				idx := n - 1
				if opts[idx].Disabled {
					if _, wErr := fmt.Fprintf(w, "Error: option %d is disabled\n", n); wErr != nil {
						return wErr
					}
					bad = true
					break
				}
				if !seen[idx] {
					seen[idx] = true
					picked = append(picked, opts[idx].Value)
				}
			}
			if bad {
				continue
			}
		}
		if f.minSelect > 0 && len(picked) < f.minSelect {
			if _, wErr := fmt.Fprintf(w, "Error: select at least %d item(s)\n", f.minSelect); wErr != nil {
				return wErr
			}
			continue
		}
		if f.limit > 0 && len(picked) > f.limit {
			if _, wErr := fmt.Fprintf(w, "Error: select at most %d item(s)\n", f.limit); wErr != nil {
				return wErr
			}
			continue
		}
		if f.validate != nil {
			if vErr := f.validate(picked); vErr != nil {
				if _, wErr := fmt.Fprintf(w, "Error: %v\n", vErr); wErr != nil {
					return wErr
				}
				continue
			}
		}
		*ptr = picked
		return nil
	}
}

func (f *FieldConfirm) runAccessible(r *bufio.Reader, w io.Writer) error {
	ptr := f.valuePtr()
	if err := printAccessibleHeader(w, f.meta); err != nil {
		return err
	}
	aff, neg := f.labels()
	affLower, negLower := strings.ToLower(aff), strings.ToLower(neg)
	hint := "y/N"
	if *ptr {
		hint = "Y/n"
	}
	for {
		if _, err := fmt.Fprintf(w, "%s/%s [%s]: ", aff, neg, hint); err != nil {
			return err
		}
		line, err := readAccessibleLine(r)
		if err != nil {
			return err
		}
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "":
			return nil
		case "y", "yes", "true", "1", affLower:
			*ptr = true
			return nil
		case "n", "no", "false", "0", negLower:
			*ptr = false
			return nil
		default:
			if _, wErr := fmt.Fprintln(w, "Error: please answer yes or no"); wErr != nil {
				return wErr
			}
		}
	}
}

func (f *FieldFilePicker) runAccessible(r *bufio.Reader, w io.Writer) error {
	ptr := f.valuePtr()
	if err := printAccessibleHeader(w, f.meta); err != nil {
		return err
	}
	normExts := normalizeExtensions(f.allowedExtensions)
	if f.dir != "" {
		if _, err := fmt.Fprintf(w, "Directory: %s\n", f.dir); err != nil {
			return err
		}
	}
	if len(normExts) > 0 {
		if _, err := fmt.Fprintf(w, "Allowed extensions: %s\n", strings.Join(normExts, ", ")); err != nil {
			return err
		}
	}

	fileAllowed := f.fileAllowed || !f.dirAllowed
	dirAllowed := f.dirAllowed

	for {
		var err error
		if *ptr != "" {
			_, err = fmt.Fprintf(w, "Path [%s]: ", *ptr)
		} else {
			_, err = fmt.Fprint(w, "Path: ")
		}
		if err != nil {
			return err
		}
		line, rErr := readAccessibleLine(r)
		if rErr != nil {
			return rErr
		}
		raw := strings.TrimSpace(line)
		if raw == "" && *ptr != "" {
			raw = *ptr
		}
		if raw == "" {
			if f.validate != nil {
				if vErr := f.validate(""); vErr != nil {
					if _, wErr := fmt.Fprintf(w, "Error: %v\n", vErr); wErr != nil {
						return wErr
					}
					continue
				}
				*ptr = ""
				return nil
			}
			if _, wErr := fmt.Fprintln(w, "Error: path cannot be empty"); wErr != nil {
				return wErr
			}
			continue
		}

		candidate := raw
		if !filepath.IsAbs(candidate) && f.dir != "" {
			candidate = filepath.Join(f.dir, candidate)
		} else {
			candidate = filepath.Clean(candidate)
		}

		info, statErr := os.Stat(candidate)
		if statErr != nil {
			if _, wErr := fmt.Fprintf(w, "Error: %v\n", statErr); wErr != nil {
				return wErr
			}
			continue
		}
		if info.IsDir() && !dirAllowed {
			if _, wErr := fmt.Fprintln(w, "Error: path must be a file, not a directory"); wErr != nil {
				return wErr
			}
			continue
		}
		if !info.IsDir() && !fileAllowed {
			if _, wErr := fmt.Fprintln(w, "Error: path must be a directory"); wErr != nil {
				return wErr
			}
			continue
		}
		if !info.IsDir() && !matchesNormalizedExt(info.Name(), normExts) {
			if _, wErr := fmt.Fprintf(w, "Error: extension not allowed (expected %s)\n", strings.Join(normExts, ", ")); wErr != nil {
				return wErr
			}
			continue
		}
		if f.validate != nil {
			if vErr := f.validate(candidate); vErr != nil {
				if _, wErr := fmt.Fprintf(w, "Error: %v\n", vErr); wErr != nil {
					return wErr
				}
				continue
			}
		}
		*ptr = candidate
		return nil
	}
}

func (f *FieldNote) runAccessible(r *bufio.Reader, w io.Writer) error {
	if err := printAccessibleHeader(w, f.meta); err != nil {
		return err
	}
	lbl := f.nextLabel
	if lbl == "" {
		lbl = "continue"
	}
	if _, err := fmt.Fprintf(w, "Press Enter to %s... ", lbl); err != nil {
		return err
	}
	if _, err := readAccessibleLine(r); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}
