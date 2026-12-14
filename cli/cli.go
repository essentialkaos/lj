package cli

// ////////////////////////////////////////////////////////////////////////////////// //
//                                                                                    //
//                         Copyright (c) 2026 ESSENTIAL KAOS                          //
//      Apache License, Version 2.0 <https://www.apache.org/licenses/LICENSE-2.0>     //
//                                                                                    //
// ////////////////////////////////////////////////////////////////////////////////// //

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/essentialkaos/ek/v14/ansi"
	"github.com/essentialkaos/ek/v14/fmtc"
	"github.com/essentialkaos/ek/v14/fmtutil"
	"github.com/essentialkaos/ek/v14/mathutil"
	"github.com/essentialkaos/ek/v14/options"
	"github.com/essentialkaos/ek/v14/pager"
	"github.com/essentialkaos/ek/v14/strutil"
	"github.com/essentialkaos/ek/v14/support"
	"github.com/essentialkaos/ek/v14/support/deps"
	"github.com/essentialkaos/ek/v14/terminal"
	"github.com/essentialkaos/ek/v14/terminal/tty"
	"github.com/essentialkaos/ek/v14/timeutil"
	"github.com/essentialkaos/ek/v14/usage"
	"github.com/essentialkaos/ek/v14/usage/completion/bash"
	"github.com/essentialkaos/ek/v14/usage/completion/fish"
	"github.com/essentialkaos/ek/v14/usage/completion/zsh"
	"github.com/essentialkaos/ek/v14/usage/man"
	"github.com/essentialkaos/ek/v14/usage/update"

	"github.com/tidwall/gjson"
)

// ////////////////////////////////////////////////////////////////////////////////// //

// Basic utility info
const (
	APP  = "lj"
	VER  = "0.6.0"
	DESC = "Tool for viewing JSON logs"
)

// ////////////////////////////////////////////////////////////////////////////////// //

// Options
const (
	OPT_FOLLOW      = "F:follow"
	OPT_STRICT      = "S:strict"
	OPT_FIND        = "f:find"
	OPT_TIME_LAYOUT = "t:time"
	OPT_NO_PAGER    = "NP:no-pager"
	OPT_NO_COLOR    = "NC:no-color"
	OPT_HELP        = "h:help"
	OPT_VER         = "v:version"

	OPT_UPDATE       = "U:update"
	OPT_VERB_VER     = "vv:verbose-version"
	OPT_COMPLETION   = "completion"
	OPT_GENERATE_MAN = "generate-man"
)

// ////////////////////////////////////////////////////////////////////////////////// //

const (
	TYPE_UNKNOWN uint8 = iota
	TYPE_STRING
	TYPE_NUMBER
	TYPE_BOOL
	TYPE_NIL
)

// ////////////////////////////////////////////////////////////////////////////////// //

// States of data source in follow mode
const (
	STATE_UNCHANGED uint8 = iota
	STATE_ROTATED
	STATE_TRUNCATED
)

// STATE_SEPARATOR_COLOR_TAG is a color tag for state change separators
const STATE_SEPARATOR_COLOR_TAG = "{c}"

// ////////////////////////////////////////////////////////////////////////////////// //

// Field is JSON field
type Field struct {
	Name  string
	Value string
	Type  uint8
}

// ////////////////////////////////////////////////////////////////////////////////// //

// optMap contains information about all supported options
var optMap = options.Map{
	OPT_FOLLOW:      {Type: options.BOOL},
	OPT_STRICT:      {Type: options.BOOL},
	OPT_FIND:        {Mergeble: true},
	OPT_TIME_LAYOUT: {Value: "iso-8601"},
	OPT_NO_PAGER:    {Type: options.BOOL},
	OPT_NO_COLOR:    {Type: options.BOOL},
	OPT_HELP:        {Type: options.BOOL},
	OPT_VER:         {Type: options.MIXED},

	OPT_VERB_VER:     {Type: options.BOOL},
	OPT_COMPLETION:   {},
	OPT_GENERATE_MAN: {Type: options.BOOL},
}

// color tags for app name and version
var colorTagApp, colorTagVer string

// textColors is map with message text colors
var textColors = map[string]string{
	"":      "",
	"debug": "{s-}",
	"info":  "",
	"warn":  "{#220}",
	"error": "{#208}",
	"fatal": "{#196}",
}

// textColors is a map with marker colors
var markerColors = map[string]string{
	"":      "{s-}",
	"debug": "{s-}",
	"info":  "{s-}",
	"warn":  "{#220}",
	"error": "{#208}",
	"fatal": "{#196}",
}

// labels is a map with level labels
var labels = map[string]string{
	"warn":  "WARN",
	"error": "ERR",
	"fatal": "CRIT",
}

// typeColors is a maps with field types colors
var typeColors = map[uint8]string{
	TYPE_UNKNOWN: "",
	TYPE_STRING:  "{#65}",
	TYPE_NUMBER:  "{*}{#109}",
	TYPE_NIL:     "{*}{s}",
	TYPE_BOOL:    "{#74}",
}

// stateTitles is a map with separator titles for data source state changes
var stateTitles = map[uint8]string{
	STATE_ROTATED:   "file rotated",
	STATE_TRUNCATED: "file truncated",
}

// strictMode strict mode flag
var strictMode bool

// highlights is slice with texts to highlight
var highlights Highlights

// timeLayout is time layout for parsing time
var timeLayout string

// lastSizeCheck is last check of terminal size
var lastSizeCheck time.Time

// terminalWidth is width of terminal
var terminalWidth int

// follow is a flag for follow mode
var follow bool

// ////////////////////////////////////////////////////////////////////////////////// //

// Run is main utility function
func Run(gitRev string, gomod []byte) {
	preConfigureUI()
	preConfigureOptions()

	args, errs := options.Parse(optMap)

	if !errs.IsEmpty() {
		terminal.Error("Options parsing errors:")
		terminal.Error(errs.ErrorWithPrefix(" - "))
		os.Exit(1)
	}

	configureUI()

	switch {
	case options.Has(OPT_COMPLETION):
		os.Exit(printCompletion())
	case options.Has(OPT_GENERATE_MAN):
		printMan()
		os.Exit(0)
	case options.GetB(OPT_VER):
		genAbout(gitRev).Print(options.GetS(OPT_VER))
		os.Exit(0)
	case options.GetB(OPT_VERB_VER):
		support.Collect(APP, VER).
			WithRevision(gitRev).
			WithDeps(deps.Extract(gomod)).
			Print()
		os.Exit(0)
	case withSelfUpdate && options.GetB(OPT_UPDATE):
		os.Exit(updateBinary())
	case options.GetB(OPT_HELP) || (!hasStdinData() && len(args) == 0):
		genUsage().Print()
		os.Exit(0)
	}

	err := process(args)

	if err != nil {
		terminal.Error(err.Error())
		os.Exit(1)
	}
}

// ////////////////////////////////////////////////////////////////////////////////// //

// preConfigureUI preconfigures UI based on information about user terminal
func preConfigureUI() {
	if !tty.IsTTY() {
		fmtc.DisableColors = true
	}

	switch {
	case fmtc.IsTrueColorSupported():
		colorTagApp, colorTagVer = "{*}{#35D0B6}", "{#35D0B6}"
	case fmtc.Is256ColorsSupported():
		colorTagApp, colorTagVer = "{*}{#79}", "{#79}"
	default:
		colorTagApp, colorTagVer = "{*}{c}", "{c}"
	}

	fmtutil.SeparatorColorTag = "{s-}"
	fmtutil.SeparatorTitleColorTag = "{s-}"
	fmtutil.SeparatorTitleAlign = fmtutil.CENTER

	options.MergeSymbol = "\n"

	lastSizeCheck = time.Now()
	terminalWidth = tty.GetWidth()
}

// preConfigureOptions preconfigures command-line options based on build tags
func preConfigureOptions() {
	optMap.SetIf(withSelfUpdate, OPT_UPDATE, &options.V{Type: options.MIXED})
}

// configureUI configures user interface
func configureUI() {
	if options.GetB(OPT_NO_COLOR) {
		fmtc.DisableColors = true
	}

	follow = options.GetB(OPT_FOLLOW)
}

// process starts arguments processing
func process(args options.Arguments) error {
	source, filters, err := getDataSource(args)

	if err != nil {
		return err
	}

	strictMode = options.GetB(OPT_STRICT)
	timeLayout = getTimeLayout(options.GetS(OPT_TIME_LAYOUT))

	if options.Has(OPT_FIND) {
		highlights = Highlights(strings.Split(options.GetS(OPT_FIND), "\n"))
	}

	if options.GetB(OPT_FOLLOW) {
		readDataStream(source, parseFilters(filters))
	} else {
		readData(source, parseFilters(filters))
	}

	return nil
}

// getSource returns data source
func getDataSource(args options.Arguments) (*os.File, []string, error) {
	if hasStdinData() {
		return os.Stdin, args.Strings(), nil
	}

	fd, err := os.OpenFile(args.Get(0).Clean().String(), os.O_RDONLY, 0)

	if err != nil {
		return nil, nil, fmt.Errorf("Can't open file for reading: %w", err)
	}

	return fd, args[1:].Strings(), nil
}

// readData reads all data from given source
func readData(source *os.File, filters Filters) {
	r := bufio.NewReader(source)
	s := bufio.NewScanner(r)

	if !options.GetB(OPT_NO_PAGER) {
		if pager.Setup() == nil {
			defer pager.Complete()
		}
	}

	for s.Scan() {
		data := s.Text()
		data = strings.TrimSpace(data)

		if data == "" {
			continue
		}

		renderLine(data, filters)
	}

	source.Close()
}

// readDataStream reads stream of data from given source
func readDataStream(source *os.File, filters Filters) {
	defer func() { source.Close() }()

	r := bufio.NewReader(source)
	lastPrint := time.Now()
	lastCheck := time.Now()
	isStdin := source == os.Stdin

	processLine := func(line string) {
		line = strings.TrimRight(line, "\r\n")

		if line == "" {
			return
		}

		if time.Since(lastPrint) > 30*time.Second {
			fmtutil.Separator(true, timeutil.Pretty(time.Since(lastPrint)).Short(true))
		}

		if renderLine(line, filters) {
			lastPrint = time.Now()
		}
	}

	for {
		if !isStdin && time.Since(lastCheck) > time.Second {
			lastCheck = time.Now()

			var state uint8

			source, state = updateSource(source, r, processLine)

			if state != STATE_UNCHANGED {
				printStateSeparator(state)
				lastPrint = time.Now()
			}
		}

		line, err := r.ReadString('\n')

		if line != "" {
			processLine(line)
		}

		if err == nil {
			continue
		}

		if !errors.Is(err, io.EOF) {
			terminal.Error("Read error: %v", err)
			break
		}

		if isStdin {
			break
		}

		time.Sleep(50 * time.Millisecond)
	}
}

// printStateSeparator prints colored separator for data source state change
func printStateSeparator(state uint8) {
	colorTag, titleColorTag := fmtutil.SeparatorColorTag, fmtutil.SeparatorTitleColorTag

	fmtutil.SeparatorColorTag = STATE_SEPARATOR_COLOR_TAG
	fmtutil.SeparatorTitleColorTag = STATE_SEPARATOR_COLOR_TAG

	fmtutil.Separator(true, stateTitles[state])

	fmtutil.SeparatorColorTag = colorTag
	fmtutil.SeparatorTitleColorTag = titleColorTag
}

// updateSource checks state of source file and returns updated source if file
// was rotated or truncated
func updateSource(
	source *os.File, r *bufio.Reader, processLine func(string),
) (*os.File, uint8) {
	fdInfo, err := source.Stat()

	if err != nil {
		terminal.Error("Can't get info about file: %v", err)
		return source, STATE_UNCHANGED
	}

	pathInfo, err := os.Stat(source.Name())

	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			terminal.Error("Can't get info about file: %v", err)
		}

		return source, STATE_UNCHANGED
	}

	// Path exists and points to the same file, but file can be truncated
	// (copytruncate rotation)
	if os.SameFile(fdInfo, pathInfo) {
		return checkTruncation(source, r, pathInfo, processLine)
	}

	// Only regular files can be followed (opening directory or fifo can lead
	// to read error or hang)
	if !pathInfo.Mode().IsRegular() {
		return source, STATE_UNCHANGED
	}

	return reopenSource(source, r, processLine)
}

// checkTruncation checks if file was truncated (copytruncate rotation) and
// rewinds it to the beginning
func checkTruncation(
	source *os.File, r *bufio.Reader, pathInfo os.FileInfo, processLine func(string),
) (*os.File, uint8) {
	pos, err := source.Seek(0, io.SeekCurrent)

	if err != nil || pathInfo.Size() >= pos {
		return source, STATE_UNCHANGED
	}

	// Lines read from the file but not passed to process line function yet
	// must be printed before file is rewound
	flushBuffered(r, processLine)

	_, err = source.Seek(0, io.SeekStart)

	if err != nil {
		terminal.Error("Can't rewind file: %v", err)
		return source, STATE_UNCHANGED
	}

	r.Reset(source)

	return source, STATE_TRUNCATED
}

// flushBuffered passes lines buffered by reader to process line function
func flushBuffered(r *bufio.Reader, processLine func(string)) {
	size := r.Buffered()

	if size == 0 {
		return
	}

	data, err := r.Peek(size)

	if err != nil {
		return
	}

	for _, line := range strings.SplitAfter(string(data), "\n") {
		processLine(line)
	}

	r.Discard(size)
}

// reopenSource opens new file for reading, prints remaining data from rotated
// file and returns source of new file
func reopenSource(
	source *os.File, r *bufio.Reader, processLine func(string),
) (*os.File, uint8) {
	newSource, err := os.OpenFile(source.Name(), os.O_RDONLY, 0)

	if err != nil {
		terminal.Error("Can't open file for reading: %v", err)
		return source, STATE_UNCHANGED
	}

	// Data written to a rotated file must be printed before switching to a
	// new file. Draining also handles case when writer still holds descriptor
	// of rotated file: new file stays empty, so records are read from rotated
	// file until writer reopens log
	for {
		line, err := r.ReadString('\n')

		if line != "" {
			processLine(line)
		}

		if err != nil {
			break
		}
	}

	source.Close()

	r.Reset(newSource)

	return newSource, STATE_ROTATED
}

// renderLine renders log line
func renderLine(line string, filters Filters) bool {
	var msg, level, caller string
	var ts float64
	var fields []Field

	json := gjson.Parse(line)

	if !json.IsObject() {
		if strictMode {
			return false
		}

		fmtc.If(!fmtc.DisableColors).Print("{#169}▎{!}")
		fmtc.Printfn("{s-}%s{!}", line)

		return true
	}

	json.ForEach(func(k, v gjson.Result) bool {
		key := k.String()

		switch key {
		case "msg", "log":
			msg = v.String()
		case "level":
			level = v.String()
		case "caller":
			caller = v.String()
		case "ts":
			ts = v.Float()
		case "time":
			tt, err := time.Parse(timeLayout, v.String())
			if err == nil {
				ts = float64(tt.Unix())
			}
		default:
			switch v.Type {
			case gjson.String:
				fields = append(fields, Field{key, fmt.Sprintf("\"%s\"", v.Value()), TYPE_STRING})
			case gjson.False, gjson.True:
				fields = append(fields, Field{key, fmt.Sprintf("%t", v.Bool()), TYPE_BOOL})
			case gjson.Null:
				fields = append(fields, Field{key, "nil", TYPE_NIL})
			case gjson.Number:
				fields = append(fields, Field{key, v.String(), TYPE_NUMBER})
			default:
				fields = append(fields, Field{key, fmt.Sprintf("%v", v.Value()), TYPE_UNKNOWN})
			}
		}

		return true
	})

	if msg == "" {
		return false
	}

	if len(filters) != 0 && !filters.IsMatch(json.Map()) {
		return false
	}

	recDate := time.UnixMicro(int64(ts * 1_000_000))
	markerColor := markerColors[level]

	if len(highlights) > 0 {
		var found bool

		msg, found = highlights.Apply(msg)

		if found {
			markerColor = "{#112}"
		}
	}

	fmtc.If(!fmtc.DisableColors).Print(markerColor + "▎{!}")

	fmtc.Printf(
		"{s-}[ {s}%s{s-}.%s ]{!} ",
		timeutil.Format(recDate, "%y/%m/%d %H:%M:%S"),
		timeutil.Format(recDate, "%K"),
	)

	switch level {
	case "warn", "error", "fatal":
		fmtc.If(!fmtc.DisableColors).Printf(textColors[level]+"{@}{*} %s {!} ", labels[level])
		fmtc.If(fmtc.DisableColors).Printf("[%s] ", labels[level])
	}

	if caller != "" {
		fmtc.Printf("{s-}({&}%s{!&}){!} ", caller)
	}

	fmtc.Printf(
		textColors[level]+"%s{!}\n",
		formatMessage(msg, level, labels[level], caller),
	)

	if len(fields) != 0 {
		prefixSize := 26

		if caller != "" {
			prefixSize += len(caller) + 3
		}

		renderFields(level, prefixSize, fields)
	}

	return true
}

// renderFields renders log fields
func renderFields(level string, prefixSize int, fields []Field) {
	var lineLen int

	buf := &bytes.Buffer{}

	for _, f := range fields {
		if lineLen > 0 && lineLen+f.Size() > 88 {
			fmtc.If(!fmtc.DisableColors).Print(markerColors[level] + "▎{!}")
			fmt.Print(strings.Repeat(" ", prefixSize))
			fmtc.Println(buf.String())
			buf.Reset()
			lineLen = 0
		}

		if lineLen > 0 {
			buf.WriteString(" {s-}•{!} ")
			lineLen += 3
		}

		fmt.Fprintf(
			buf, "{#243}{&}%s{!}{s-}:{!}"+typeColors[f.Type]+"%s{!}",
			f.Name, f.Value,
		)

		lineLen += f.Size()
	}

	if buf.Len() != 0 {
		fmtc.If(!fmtc.DisableColors).Print(markerColors[level] + "▎{!}")
		fmt.Print(strings.Repeat(" ", prefixSize))
		fmtc.Println(buf.String())
	}
}

// hasStdinData return true if there is some data in stdin
func hasStdinData() bool {
	stdin, err := os.Stdin.Stat()

	if err != nil {
		return false
	}

	if stdin.Mode()&os.ModeCharDevice != 0 {
		return false
	}

	return true
}

// formatMessage formats message text
func formatMessage(msg, level, label, caller string) string {
	if follow && time.Since(lastSizeCheck) > time.Second {
		lastSizeCheck = time.Now()
		terminalWidth = tty.GetWidth()
	}

	prefixSize := 26 +
		mathutil.B(caller != "", len(caller)+3, 0) +
		mathutil.B(label != "", len(label)+3, 0)

	maxLineSize := terminalWidth - prefixSize - 1

	if !strings.ContainsRune(msg, '\n') && strutil.Len(msg) < maxLineSize {
		return msg
	}

	var msgBuf, wordBuf bytes.Buffer
	var curSize int

	for _, r := range msg {
		switch r {
		case '\n':
			wordBuf.WriteString(fmtc.Render("{c}\\n{!}" + textColors[level]))

		case '\t':
			wordBuf.WriteString(fmtc.Render("{m}↦{!}" + textColors[level]))

		case ' ':
			if curSize+wordBuf.Len() > maxLineSize {
				msgBuf.WriteRune('\n')

				msgBuf.WriteString(fmtc.Render(
					markerColors[level] + "▎{!}" +
						strings.Repeat(" ", prefixSize) +
						textColors[level],
				))

				curSize = len(ansi.Remove(wordBuf.String()))
			}

			curSize += len(ansi.Remove(wordBuf.String())) + 1
			wordBuf.WriteTo(&msgBuf)
			wordBuf.Reset()
			msgBuf.WriteRune(' ')

		default:
			wordBuf.WriteRune(r)
		}
	}

	if wordBuf.Len() > 0 {
		wordBuf.WriteTo(&msgBuf)
		wordBuf.Reset()
	}

	return msgBuf.String()
}

// getTimeLayout returns time layout for time.Parse
func getTimeLayout(layout string) string {
	switch strings.ToLower(layout) {
	case "8601", "iso-8601", "iso8601":
		return "2006-01-02T15:04:05Z"
	case "822", "rfc-822", "rfc822":
		return time.RFC822
	case "822z", "rfc-822z", "rfc822z":
		return time.RFC822Z
	case "850", "rfc-850", "rfc850":
		return time.RFC850
	case "1123", "rfc-1123", "rfc1123":
		return time.RFC1123
	case "1123z", "rfc-1123z", "rfc1123z":
		return time.RFC1123Z
	case "3339", "rfc-3339", "rfc3339":
		return time.RFC3339
	case "3339n", "3339nano", "rfc-3339nano", "rfc-3339-nano", "rfc3339nano":
		return time.RFC3339Nano
	}

	return layout
}

// ////////////////////////////////////////////////////////////////////////////////// //

// Size returns visual size of the field
func (f Field) Size() int {
	if f.Type == TYPE_STRING {
		return len(f.Name) + len(f.Value) + 3
	}

	return len(f.Name) + len(f.Value) + 1
}

// ////////////////////////////////////////////////////////////////////////////////// //

// printCompletion prints completion for given shell
func printCompletion() int {
	info := genUsage()

	switch options.GetS(OPT_COMPLETION) {
	case "bash":
		fmt.Print(bash.Generate(info, APP))
	case "fish":
		fmt.Print(fish.Generate(info, APP))
	case "zsh":
		fmt.Print(zsh.Generate(info, optMap, APP))
	default:
		return 1
	}

	return 0
}

// printMan prints man page
func printMan() {
	fmt.Println(man.Generate(genUsage(), genAbout("")))
}

// genUsage generates usage info
func genUsage() *usage.Info {
	info := usage.NewInfo("", "?source|filter", "?filter…")

	info.AddSpoiler(`You can filter log records using a simple query language.

  {s}•{!} {b}value{!}        {s}—{!} search for occurrences in {c}msg{!} field
  {s}•{!} {c}field{!}{s}:{!}{b}value{!}  {s}—{!} positive exact search
  {s}•{!} {c}field{!}{s}:{!}{y}!{!}{b}value{!} {s}—{!} negative exact search
  {s}•{!} {c}field{!}{s}:{!}{y}~{!}{b}value{!} {s}—{!} search for occurrences
  {s}•{!} {c}field{!}{s}:{!}{y}>{!}{b}value{!} {s}—{!} equal or greater
  {s}•{!} {c}field{!}{s}:{!}{y}<{!}{b}value{!} {s}—{!} equal or less`)

	info.AppNameColorTag = colorTagApp

	info.AddOption(OPT_FOLLOW, "Read log stream")
	info.AddOption(OPT_STRICT, "Don't print non-JSON data")
	info.AddOption(OPT_FIND, "Find and highlight part of message {s}(repeatable){!}", "text")
	info.AddOption(OPT_TIME_LAYOUT, "Date/time layout {s-}(name or Go time layout){!}", "layout")
	info.AddOption(OPT_NO_PAGER, "Disable pager")
	info.AddOption(OPT_NO_COLOR, "Disable colors in output")

	if withSelfUpdate {
		info.AddOption(OPT_UPDATE, "Update application to the latest version")
	}

	info.AddOption(OPT_HELP, "Show this help message")
	info.AddOption(OPT_VER, "Show version")

	info.AddRawExample(
		"lj log.json",
		"Read log file",
	)

	info.AddRawExample(
		"lj < log.json",
		"Read log file from redirect",
	)

	info.AddRawExample(
		"lj -NP log.json",
		"Read log file with disabled pager",
	)

	info.AddRawExample(
		"tail -100 log.json | lj -t rfc-850",
		"Read log file from the tail command and use RFC-850 format for date",
	)

	info.AddRawExample(
		"kubectl logs -f mypod | lj -F -f update -f 'delete user'",
		"Read log from k8s pod and highlight phrases \"update\" and \"delete user\"",
	)

	info.AddRawExample(
		"lj log.json level:warn 'caller:~app/db.go' 'proc-time:>15'",
		"Read log file and filter records",
	)

	return info
}

// genAbout generates info about version
func genAbout(gitRev string) *usage.About {
	about := &usage.About{
		App:     APP,
		Version: VER,
		Desc:    DESC,
		Year:    2009,
		Owner:   "ESSENTIAL KAOS",

		AppNameColorTag: colorTagApp,
		VersionColorTag: colorTagVer,
		DescSeparator:   "{s}—{!}",

		License:       "Apache License, Version 2.0 <https://www.apache.org/licenses/LICENSE-2.0>",
		BugTracker:    "https://github.com/essentialkaos/lj/issues",
		UpdateChecker: usage.UpdateChecker{"essentialkaos/lj", update.GitHubChecker},
	}

	if gitRev != "" {
		about.Build = "git:" + gitRev
	}

	return about
}

// ////////////////////////////////////////////////////////////////////////////////// //
