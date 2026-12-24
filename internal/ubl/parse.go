package ubl

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// Input limits.
const (
	MaxInput = 10 << 20 // 10 MiB
	MaxDepth = 64
)

// Parse errors, matched with errors.Is.
var (
	ErrNotXML       = errors.New("input is not well-formed XML")
	ErrUnsupported  = errors.New("unsupported document type or encoding")
	ErrTooLarge     = errors.New("input exceeds 10 MiB")
	ErrTooDeep      = errors.New("XML nesting deeper than 64")
	ErrDirective    = errors.New("XML directives (DOCTYPE/ENTITY) are not accepted")
	ErrTrailingData = errors.New("data after the root element")
)

// NamespaceInvoice is the UBL 2.1 Invoice namespace.
const NamespaceInvoice = "urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"

const (
	nsInvoice    = NamespaceInvoice
	nsCreditNote = "urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2"
	nsCAC        = "urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2"
	nsCBC        = "urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2"
	nsXML        = "http://www.w3.org/XML/1998/namespace"
	nsXMLNS      = "http://www.w3.org/2000/xmlns/"
)

const xmlSpace = " \t\r\n"

// ParseFile parses a regular file.
func ParseFile(path string) (*Doc, error) {
	// Stat before opening: opening a FIFO would block.
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: not a regular file", ErrUnsupported)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ParseReader(f)
}

// ParseReader reads at most MaxInput+1 bytes and parses them.
func ParseReader(r io.Reader) (*Doc, error) {
	b, err := io.ReadAll(io.LimitReader(r, MaxInput+1))
	if err != nil {
		return nil, fmt.Errorf("read input: %w", err)
	}
	return Parse(b)
}

// frame is one open element.
type frame struct {
	name  xml.Name          // as written: Space holds the prefix
	binds map[string]string // namespaces declared on this element
	node  *node             // nil when the element is not read
	seen  map[*node]int     // occurrences of singleton children
	index map[*node]int     // occurrences of repeatable children
	step  string            // path step, set for read elements
	text  []byte
	attrs map[xml.Name]string
}

type parser struct {
	stack []frame
	b     builder
	dups  map[string]int // path -> position in Doc.Duplicates
}

// Parse parses an in-memory invoice.
func Parse(b []byte) (*Doc, error) {
	if len(b) > MaxInput {
		return nil, ErrTooLarge
	}
	body := bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
	for _, sig := range []string{"\xFF\xFE", "\xFE\xFF", "<\x00", "\x00<"} {
		if bytes.HasPrefix(body, []byte(sig)) {
			return nil, fmt.Errorf("%w: UTF-16 input is not supported; convert to UTF-8", ErrUnsupported)
		}
	}

	dec := xml.NewDecoder(bytes.NewReader(body))
	dec.CharsetReader = func(string, io.Reader) (io.Reader, error) {
		return nil, fmt.Errorf("%w: only UTF-8 input is supported", ErrUnsupported)
	}
	p := &parser{b: builder{doc: &Doc{Raw: b}, extra: map[string]int{}}, dups: map[string]int{}}
	rootSeen := false
	for {
		offset := dec.InputOffset()
		// RawToken keeps prefixes as written, so that an undeclared prefix can
		// be told apart from a namespace URI. Nesting is checked here instead.
		tok, err := dec.RawToken()
		if err == io.EOF {
			break
		}
		afterRoot := rootSeen && len(p.stack) == 0
		if err != nil {
			switch {
			case errors.Is(err, ErrUnsupported):
				return nil, err
			case afterRoot:
				return nil, fmt.Errorf("%w: %v", ErrTrailingData, err)
			}
			return nil, fmt.Errorf("%w: %v", ErrNotXML, err)
		}
		switch t := tok.(type) {
		case xml.Directive:
			return nil, ErrDirective
		case xml.ProcInst:
			if strings.EqualFold(t.Target, "xml") && offset != 0 {
				return nil, fmt.Errorf("%w: XML declaration is not at the start", ErrNotXML)
			}
		case xml.StartElement:
			if afterRoot {
				return nil, ErrTrailingData
			}
			rootSeen = true
			if err := p.start(t); err != nil {
				return nil, err
			}
		case xml.EndElement:
			if len(p.stack) == 0 || p.stack[len(p.stack)-1].name != t.Name {
				if afterRoot {
					return nil, ErrTrailingData
				}
				return nil, fmt.Errorf("%w: unexpected end tag", ErrNotXML)
			}
			p.end()
		case xml.CharData:
			if len(p.stack) > 0 {
				top := &p.stack[len(p.stack)-1]
				if top.node != nil && top.node.set != nil {
					top.text = append(top.text, t...)
				}
			} else if len(bytes.Trim(t, xmlSpace)) > 0 {
				if afterRoot {
					return nil, ErrTrailingData
				}
				return nil, fmt.Errorf("%w: text before the root element", ErrNotXML)
			}
		}
	}
	if !rootSeen || len(p.stack) > 0 {
		return nil, fmt.Errorf("%w: unexpected end of input", ErrNotXML)
	}
	return p.b.doc, nil
}

// lookup resolves a prefix against the new element and the open ones.
func (p *parser) lookup(binds map[string]string, prefix string) (string, error) {
	if uri, ok := binds[prefix]; ok {
		return uri, nil
	}
	for i := len(p.stack) - 1; i >= 0; i-- {
		if uri, ok := p.stack[i].binds[prefix]; ok {
			return uri, nil
		}
	}
	switch prefix {
	case "":
		return "", nil
	case "xml":
		return nsXML, nil
	}
	return "", fmt.Errorf("%w: undeclared namespace prefix %q", ErrUnsupported, prefix)
}

// namespaces returns the declarations on an element.
func namespaces(attrs []xml.Attr) (map[string]string, error) {
	var binds map[string]string
	for _, a := range attrs {
		var prefix string
		switch {
		case a.Name.Space == "" && a.Name.Local == "xmlns":
		case a.Name.Space == "xmlns":
			prefix = a.Name.Local
			if a.Value == "" || prefix == "xmlns" || (prefix == "xml") != (a.Value == nsXML) || a.Value == nsXMLNS {
				return nil, fmt.Errorf("%w: illegal namespace declaration", ErrNotXML)
			}
		default:
			continue
		}
		if binds == nil {
			binds = map[string]string{}
		}
		binds[prefix] = a.Value
	}
	return binds, nil
}

func (p *parser) start(t xml.StartElement) error {
	if len(p.stack) >= MaxDepth {
		return ErrTooDeep
	}
	binds, err := namespaces(t.Attr)
	if err != nil {
		return err
	}
	space, err := p.lookup(binds, t.Name.Space)
	if err != nil {
		return err
	}
	name := xml.Name{Space: space, Local: t.Name.Local}

	// Check attributes, and index them by expanded name.
	var attrs map[xml.Name]string
	if len(t.Attr) > 0 {
		attrs = make(map[xml.Name]string, len(t.Attr))
	}
	for _, a := range t.Attr {
		key := a.Name
		if key.Space != "" && key.Space != "xmlns" {
			if key.Space, err = p.lookup(binds, key.Space); err != nil {
				return err
			}
		}
		if _, dup := attrs[key]; dup {
			return fmt.Errorf("%w: duplicate attribute", ErrNotXML)
		}
		attrs[key] = a.Value
	}

	f := frame{name: t.Name, binds: binds, attrs: attrs}
	if len(p.stack) == 0 {
		if err := checkRoot(name); err != nil {
			return err
		}
		p.b.doc.Root, p.b.doc.RootNS = name.Local, name.Space
		f.node, f.step = schema, "ubl:Invoice"
	} else if parent := &p.stack[len(p.stack)-1]; parent.node != nil {
		if n := parent.node.children[name]; n != nil {
			f.node, f.step = p.enter(parent, n)
		}
	}
	p.stack = append(p.stack, f)
	if f.node != nil && f.node.open != nil {
		f.node.open(&p.b)
	}
	return nil
}

func checkRoot(name xml.Name) error {
	switch {
	case name.Space == nsInvoice && name.Local == "Invoice":
		return nil
	case name.Space == nsCreditNote && name.Local == "CreditNote":
		return fmt.Errorf("%w: CreditNote-2 root is not supported (ZATCA credit and debit notes use the Invoice root with a type code)", ErrUnsupported)
	}
	return fmt.Errorf("%w: root element is not a UBL 2.1 Invoice", ErrUnsupported)
}

// enter counts an occurrence of a read child. A repeated singleton is recorded
// and its whole subtree is ignored, so the first value is kept.
func (p *parser) enter(parent *frame, n *node) (*node, string) {
	if n.repeated {
		if parent.index == nil {
			parent.index = map[*node]int{}
		}
		parent.index[n]++
		return n, fmt.Sprintf("%s[%d]", n.label, parent.index[n])
	}
	if parent.seen == nil {
		parent.seen = map[*node]int{}
	}
	parent.seen[n]++
	if count := parent.seen[n]; count > 1 {
		if n.unique {
			p.duplicate(p.path()+"/"+n.label, count)
		}
		return nil, ""
	}
	return n, n.label
}

func (p *parser) path() string {
	var b strings.Builder
	for _, f := range p.stack {
		b.WriteString("/" + f.step)
	}
	return b.String()
}

func (p *parser) duplicate(path string, count int) {
	d := p.b.doc
	i, ok := p.dups[path]
	if !ok {
		i = len(d.Duplicates)
		p.dups[path] = i
		d.Duplicates = append(d.Duplicates, DuplicateHit{Path: path})
	}
	d.Duplicates[i].Count = count
}

func (p *parser) end() {
	f := &p.stack[len(p.stack)-1]
	if f.node != nil {
		if f.node.set != nil {
			f.node.set(&p.b, strings.Trim(string(f.text), xmlSpace), f.attrs)
		}
		if f.node.close != nil {
			if path := f.node.close(&p.b); path != "" {
				p.b.extra[path]++
				p.duplicate(path, p.b.extra[path]+1)
			}
		}
	}
	p.stack = p.stack[:len(p.stack)-1]
}
