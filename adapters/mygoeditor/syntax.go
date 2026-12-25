package mygoeditor

import (
	"strings"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/lhjZY/asaki-editor"
	"github.com/lhjZY/asaki-editor/theme"
)

// Keep one lexical result per fence. A multiline string or comment may cross
// paragraph boundaries, so tokenize the body once, then split by byte offsets.
type codeBlock struct {
	declared, body, language string
	detect                   bool
	texts                    []string // each line's text, to reuse tokens while one is pending
	lines                    [][]editor.Token
	pending                  bool // a newer highlight is on its way
	hint                     *ui.TextLayout
	hintFont                 string
}

type codeLine struct {
	block *codeBlock
	index int
}

// Blocks up to syncLimit bytes highlight as the text changes, in well
// under a millisecond. Larger ones highlight on another goroutine: until
// the result arrives, unchanged lines keep their colours and changed ones
// show plain, and a result for text since edited is dropped.
const syncLimit = 32 << 10

type codeJob struct {
	id             uint64
	declared, body string
	detect         bool
	gen            uint64 // the mount that asked
}

// highlighter runs one highlight per block at a time. A request while one
// runs waits as the next, replacing any request already waiting, so fast
// typing never piles up work.
type highlighter struct {
	mu      sync.Mutex
	running map[uint64]bool
	queued  map[uint64]codeJob
	done    map[uint64]*codeBlock
	fresh   bool
	wake    func()
	// gen counts mounts. A goroutine of an earlier one finishes its
	// highlight, which cannot be interrupted, and drops it.
	gen uint64
}

// start readies the highlighter for a mount that wakes the view with wake.
func (h *highlighter) start(wake func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.gen++
	h.running, h.queued, h.done = map[uint64]bool{}, map[uint64]codeJob{}, map[uint64]*codeBlock{}
	h.fresh, h.wake = false, wake
}

// stop forgets what the mount asked for: what waits is dropped, what runs
// is dropped when it ends, and nothing wakes the view again.
func (h *highlighter) stop() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.gen++
	h.running, h.queued, h.done = map[uint64]bool{}, map[uint64]codeJob{}, map[uint64]*codeBlock{}
	h.fresh, h.wake = false, nil
}

func (h *highlighter) request(job codeJob) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.running == nil {
		h.running, h.queued, h.done = map[uint64]bool{}, map[uint64]codeJob{}, map[uint64]*codeBlock{}
	}
	job.gen = h.gen
	if h.running[job.id] {
		h.queued[job.id] = job
		return
	}
	h.running[job.id] = true
	go h.run(job)
}

func (h *highlighter) run(job codeJob) {
	for {
		block := highlight(job.declared, job.body, job.detect)
		h.mu.Lock()
		if job.gen != h.gen {
			h.mu.Unlock()
			return
		}
		h.done[job.id] = block
		h.fresh = true
		next, ok := h.queued[job.id]
		delete(h.queued, job.id)
		if !ok {
			h.running[job.id] = false
		}
		wake := h.wake
		h.mu.Unlock()
		if wake != nil {
			wake()
		}
		if !ok {
			return
		}
		job = next
	}
}

// asked reports a highlight for the block running or waiting to.
func (h *highlighter) asked(id uint64) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	_, queued := h.queued[id]
	return h.running[id] || queued
}

// take returns the finished block for a fence if it matches the text now.
func (h *highlighter) take(id uint64, declared, body string, detect bool) *codeBlock {
	h.mu.Lock()
	defer h.mu.Unlock()
	b := h.done[id]
	if b == nil || b.body != body || b.declared != declared || b.detect != detect {
		return nil
	}
	delete(h.done, id)
	return b
}

// arrived reports, once, that a result came in since the last call.
func (h *highlighter) arrived() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	fresh := h.fresh
	h.fresh = false
	return fresh
}

// highlight tokenizes a block's body and splits the tokens by line.
func highlight(declared, body string, detect bool) *codeBlock {
	lang, tokens := editor.Highlight(body, declared, detect)
	b := &codeBlock{declared: declared, body: body, detect: detect, language: lang}
	offset := 0
	for _, raw := range strings.SplitAfter(body, "\n") {
		if raw == "" {
			break
		}
		text := strings.TrimSuffix(strings.TrimSuffix(raw, "\n"), "\r")
		end := offset + len(text)
		var line []editor.Token
		for len(tokens) > 0 && tokens[0].From < end {
			t := tokens[0]
			if a, c := max(offset, t.From), min(end, t.To); a < c {
				line = append(line, editor.Token{From: a - offset, To: c - offset, Category: t.Category})
			}
			if t.To > end {
				break
			}
			tokens = tokens[1:]
		}
		b.texts = append(b.texts, text)
		b.lines = append(b.lines, line)
		offset += len(raw)
	}
	return b
}

func (v *View) updateCode() {
	old := v.blocks
	v.blocks = nil
	v.tokens = nil
	if !v.writing.highlight {
		return
	}
	e := v.Engine
	for i := 0; i < e.LineCount(); {
		fence := e.LineHeader(i)
		i++
		if fence.Kind != editor.Fence || i == e.LineCount() || e.LineHeader(i).Kind != editor.CodeBlock {
			continue
		}
		start := i
		var body strings.Builder
		var texts []string
		for i < e.LineCount() {
			l := e.LineHeader(i)
			if l.Kind != editor.CodeBlock {
				break
			}
			body.WriteString(l.Text)
			body.WriteString(l.Ending)
			texts = append(texts, l.Text)
			i++
		}
		detect := v.writing.detect && fence.Language == ""
		text := body.String()
		block := old[fence.ID]
		stale := block == nil || block.body != text || block.declared != fence.Language || block.detect != detect
		if stale || block.pending {
			if len(text) <= syncLimit {
				block = highlight(fence.Language, text, detect)
			} else if done := v.highlighter.take(fence.ID, fence.Language, text, detect); done != nil {
				block = done
			} else if stale || !v.highlighter.asked(fence.ID) {
				// Changed text, or a block left waiting on a job a
				// removal dropped: ask again.
				v.highlighter.request(codeJob{id: fence.ID, declared: fence.Language, body: text, detect: detect})
				block = interim(block, fence.Language, text, detect, texts)
			}
		}
		for len(block.lines) < i-start {
			block.lines = append(block.lines, nil) // a stray \r split the body differently
		}
		if v.blocks == nil {
			v.blocks = make(map[uint64]*codeBlock)
			v.tokens = make(map[uint64]codeLine)
		}
		v.blocks[fence.ID] = block
		for j := start; j < i; j++ {
			v.tokens[e.LineHeader(j).ID] = codeLine{block, j - start}
		}
	}
}

// interim stands in while a block highlights: lines whose text is as it
// was keep their tokens; the rest show plain.
func interim(old *codeBlock, declared, body string, detect bool, texts []string) *codeBlock {
	b := &codeBlock{declared: declared, body: body, detect: detect, texts: texts, lines: make([][]editor.Token, len(texts)), pending: true}
	if old == nil {
		return b
	}
	b.language = old.language
	seen := make(map[string][]editor.Token, len(old.texts))
	for k, t := range old.texts {
		seen[t] = old.lines[k]
	}
	for k, t := range texts {
		b.lines[k] = seen[t]
	}
	return b
}

// syntaxLook is code set as a token of a category, as Incipit tells them
// apart: by colour, and names of functions and comments by a slant, and
// constants and headings by their weight too.
func syntaxLook(k look, category string, th *theme.Theme) look {
	s := th.Syntax
	switch category {
	case "kwd":
		k.ink = color(s.Keyword)
	case "section":
		k.ink, k.weight = color(s.Keyword), 700
	case "func":
		k.ink, k.italic = color(s.Function), true
	case "var", "prop":
		k.ink = color(s.Function)
	case "type", "num":
		k.ink = color(s.Number)
	case "const":
		k.ink, k.weight = color(s.Number), 600
	case "str", "ins":
		k.ink = color(s.String)
	case "cmnt":
		k.ink, k.italic = color(s.Comment), true
	case "esc", "oper", "punct":
		k.ink = color(s.Comment)
	case "err", "del":
		k.ink = color(s.Invalid)
	}
	return k
}

func color(c theme.Color) style.Color { return style.RGBA(c.R, c.G, c.B, c.Opacity()) }

// languageHint is the detected language of the block a fence row opens,
// shaped for painting, or nil when the fence names one or none was found.
func (v *View) languageHint(row *paragraph) *ui.TextLayout {
	if row.line.Kind != editor.Fence {
		return nil
	}
	b := v.blocks[row.line.ID]
	if b == nil || b.declared != "" || b.language == "" || b.language == "plain" {
		return nil
	}
	font := v.typo.mono()
	if b.hint == nil || b.hintFont != font {
		b.hint = ui.ShapeText(languageLabel(b.language), style.Of(style.Font(font), style.FontSize(13), style.Italic(true)), 0)
		b.hintFont = font
	}
	return b.hint
}
