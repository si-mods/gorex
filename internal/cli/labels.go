package cli

import (
	"fmt"
	"io"
	"strings"

	"gorex/internal/rex"
)

type labelFilter struct {
	key   string
	value string
}

// parseLabelMap parses KEY=VALUE pairs into a label map and validates each
// pair and the resulting map bounds. An empty value ("KEY=") is preserved so
// callers can delete a key via SetLabels.
func parseLabelMap(pairs []string) (map[string]string, error) {
	if len(pairs) == 0 {
		return nil, nil
	}
	out := make(map[string]string, len(pairs))
	for _, pair := range pairs {
		k, v, ok := strings.Cut(pair, "=")
		if !ok {
			return nil, fmt.Errorf("%q is not KEY=VALUE", pair)
		}
		if err := rex.ValidateLabel(k, v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	if err := rex.ValidateLabels(out); err != nil {
		return nil, err
	}
	return out, nil
}

// parseLabelFilters parses repeatable --label KEY=VALUE filters for `gorex ls`.
func parseLabelFilters(pairs []string) ([]labelFilter, error) {
	if len(pairs) == 0 {
		return nil, nil
	}
	filters := make([]labelFilter, 0, len(pairs))
	for _, pair := range pairs {
		k, v, ok := strings.Cut(pair, "=")
		if !ok {
			return nil, fmt.Errorf("%q is not KEY=VALUE", pair)
		}
		if err := rex.ValidateLabel(k, v); err != nil {
			return nil, err
		}
		filters = append(filters, labelFilter{key: k, value: v})
	}
	return filters, nil
}

// matchLabels reports whether session labels satisfy every requested filter
// (AND semantics).
func matchLabels(labels map[string]string, filters []labelFilter) bool {
	for _, f := range filters {
		got, ok := labels[f.key]
		if !ok || got != f.value {
			return false
		}
	}
	return true
}

func labelCmd(args []string, out, errOut io.Writer) (int, bool) {
	fs := flagSet("label", errOut)
	sid := targetFlag(fs)
	asJSON := fs.Bool("json", false, "print JSON")
	if code, stop := parse(fs, args); stop {
		return code, true
	}
	pairs := fs.Args()
	if len(pairs) == 0 {
		fmt.Fprintln(errOut, "gorex label: expected KEY=VALUE...")
		return ExitUsage, true
	}
	labels, err := parseLabelMap(pairs)
	if err != nil {
		fmt.Fprintln(errOut, "gorex label:", err)
		return ExitUsage, true
	}
	if sid.value() == "" {
		fmt.Fprintln(errOut, "gorex label: no session; use -s or GOREX_SESSION")
		return ExitTarget, true
	}
	c, code := connect(errOut)
	if c == nil {
		return code, true
	}
	defer c.Close()
	target, err := resolveTarget(c, sid.value())
	if err != nil {
		fmt.Fprintln(errOut, err)
		return codeFor(err), true
	}
	if err := c.SetLabels(target, labels); err != nil {
		fmt.Fprintln(errOut, err)
		return codeFor(err), true
	}
	if *asJSON {
		current := map[string]string{}
		if infos, err := c.List(); err == nil {
			if info, ok := findSession(infos, target); ok && info.Labels != nil {
				current = info.Labels
			}
		}
		WriteJSON(out, map[string]any{"session": target, "labels": current})
	}
	return ExitOK, true
}
