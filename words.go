package matrix

import (
	"fmt"
	"reflect"
	"strconv"
)

// Words are the words components write on their own: placeholders, empty states, counts and hints. They are English unless a
// program provides its own through [WordsContext]. A field left zero keeps its English default, so a program translates only
// the components it uses. The marks components draw beside a word, such as the arrow after "Details", are not part of it.
type Words struct {
	Filter     string // Placeholder of the filter field of a list, a table and a select ("Filter…").
	FilterHint string // Hint of a multi-select before its filter is typed in ("Type or / to filter…").
	Search     string // Placeholder of the search field of a [Stream] ("Search…").
	Searching  string // Shown beside the search field while a [Stream] search runs ("searching…").
	Select     string // Trigger text of a [Select] with nothing chosen ("Select…").
	NoMatches  string // Shown in a choice list that a filter left empty ("No matches").
	Loading    string // Shown while choices, files or commands load ("Loading…").
	Yes        string // Default label of the true choice of a [Confirm] ("Yes").
	No         string // Default label of the false choice of a [Confirm] ("No").

	TypeCommand string // Default placeholder of a [CommandPalette] ("Type a command…").
	NoCommands  string // Shown in a [CommandPalette] that matches nothing ("No matching commands").
	General     string // Heading of the commands that name no category, in key help ("General").

	NoFiles     string // Shown in a [FilePicker] that a query left empty ("No matching files").
	EmptyFolder string // Shown in a [FilePicker] for a directory with nothing in it ("Empty directory").
	NoChanges   string // Shown by a [DiffView] with nothing to show ("No changes").
	Image       string // The word of the label that stands in for an image a [Markdown] cannot draw ("image").
	Gap         string // Label of a chart position that has no value ("Gap").
	Root        string // Default label of the value an [Inspector] shows ("root").

	// The name of its level is the title of a notification without one in the notification center.

	Notice  string // Name of [ToastInfo] ("Notice").
	Success string // Name of [ToastSuccess] ("Success").
	Warning string // Name of [ToastWarning] ("Warning").
	Error   string // Name of [ToastError] ("Error").

	Details         string // Opens the diagnostics of a notification ("Details").
	ShowLess        string // Folds an unfolded notification ("Show less").
	Copy            string // Copies a notification from the notification center ("Copy").
	Copied          string // Shown in its place once copied ("Copied").
	Notifications   string // Title of the notification center ("Notifications").
	NoNotifications string // Shown in a notification center with nothing in it ("No notifications").
	All             string // Tab of the notification center that lists everything ("All").
	Issues          string // Tab of the notification center that lists warnings and errors ("Issues").
	CloseHint       string // Says how the notification center closes ("Esc to close").
	ClearAll        string // Button that empties the notification center ("Clear all").
	ClickToView     string // Says what a click on the count of hidden notifications does ("Click to view").

	// Matches says how many lines a [Stream] search found ("12 matches").
	Matches func(n int) string
	// Selected says how many choices a multi-select holds ("3 selected").
	Selected func(n int) string
	// AtLeast says how many choices a multi-select holds of the fewest it takes ("1/2 min").
	AtLeast func(chosen, least int) string
	// UseTyped offers what was typed as a choice of its own (`Use "main"`).
	UseTyped func(typed string) string
	// MoreLines says how many lines of a notification are folded away ("+3 more lines").
	MoreLines func(n int) string
	// MoreNotifications says how many notifications wait behind the ones shown ("+2 more notifications").
	MoreNotifications func(n int) string
	// Hunk sums up a folded part of a diff ("+4 -2, 11 lines").
	Hunk func(added, deleted, lines int) string
	// FileSize writes the size of a file in a [FilePicker] ("1.5 KB").
	FileSize func(bytes int64) string
}

// DefaultWords returns the English words.
func DefaultWords() Words {
	return Words{
		Filter:     "Filter…",
		FilterHint: "Type or / to filter…",
		Search:     "Search…",
		Searching:  "searching…",
		Select:     "Select…",
		NoMatches:  "No matches",
		Loading:    "Loading…",
		Yes:        "Yes",
		No:         "No",

		TypeCommand: "Type a command…",
		NoCommands:  "No matching commands",
		General:     "General",

		NoFiles:     "No matching files",
		EmptyFolder: "Empty directory",
		NoChanges:   "No changes",
		Image:       "image",
		Gap:         "Gap",
		Root:        "root",

		Notice:  "Notice",
		Success: "Success",
		Warning: "Warning",
		Error:   "Error",

		Details:         "Details",
		ShowLess:        "Show less",
		Copy:            "Copy",
		Copied:          "Copied",
		Notifications:   "Notifications",
		NoNotifications: "No notifications",
		All:             "All",
		Issues:          "Issues",
		CloseHint:       "Esc to close",
		ClearAll:        "Clear all",
		ClickToView:     "Click to view",

		Matches:           defaultMatches,
		Selected:          defaultSelected,
		AtLeast:           defaultAtLeast,
		UseTyped:          defaultUseTyped,
		MoreLines:         defaultMoreLines,
		MoreNotifications: defaultMoreNotifications,
		Hunk:              defaultHunk,
		FileSize:          defaultFileSize,
	}
}

func defaultMatches(n int) string  { return strconv.Itoa(n) + " matches" }
func defaultSelected(n int) string { return strconv.Itoa(n) + " selected" }
func defaultAtLeast(chosen, least int) string {
	return strconv.Itoa(chosen) + "/" + strconv.Itoa(least) + " min"
}
func defaultUseTyped(typed string) string   { return "Use \"" + typed + "\"" }
func defaultMoreLines(n int) string         { return "+" + strconv.Itoa(n) + " more lines" }
func defaultMoreNotifications(n int) string { return "+" + strconv.Itoa(n) + " more notifications" }
func defaultHunk(added, deleted, lines int) string {
	return fmt.Sprintf("+%d -%d, %d lines", added, deleted, lines)
}

func defaultFileSize(n int64) string {
	if n < 0 {
		n = 0
	}
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
		tb = 1024 * gb
	)
	switch {
	case n >= tb:
		return fmt.Sprintf("%.1f TB", float64(n)/tb)
	case n >= gb:
		return fmt.Sprintf("%.1f GB", float64(n)/gb)
	case n >= mb:
		return fmt.Sprintf("%.1f MB", float64(n)/mb)
	case n >= kb:
		return fmt.Sprintf("%.1f KB", float64(n)/kb)
	default:
		return fmt.Sprintf("%d B", n)
	}
}

// WordsContext carries the [Words] components write down the tree (and across [Portal] layers). Provide a value built once, or
// memoized, so its functions stay the same between renders and components that read it do not render again for nothing.
var WordsContext = Context[Words]{&contextKey[Words]{id: nextID.Add(1), defaultValue: DefaultWords(), complete: Words.filled}}

// UseWords returns the words in effect for the calling component: what the nearest [WordsContext] provider gives, with English for
// every field it leaves zero.
func UseWords(c *Ctx) Words {
	return Use(c, WordsContext)
}

// filled returns w with every zero field set to its English default.
func (w Words) filled() Words {
	fields, english := reflect.ValueOf(&w).Elem(), reflect.ValueOf(DefaultWords())
	for i := range fields.NumField() {
		if f := fields.Field(i); f.IsZero() {
			f.Set(english.Field(i))
		}
	}
	return w
}

// level returns the name of a toast level.
func (w Words) level(l ToastLevel) string {
	switch l {
	case ToastSuccess:
		return w.Success
	case ToastWarning:
		return w.Warning
	case ToastError:
		return w.Error
	default:
		return w.Notice
	}
}
