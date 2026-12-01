package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
)

// scanDumpForSwitching reads an SQL dump and refuses statements that would
// act outside the database the client was started on: USE, CONNECT, SOURCE,
// CREATE, DROP or ALTER of a DATABASE or SCHEMA, and mariadb client
// backslash commands such as \u. The check follows quoting and comments so
// a row value that merely contains "USE x;" passes, and it reads the
// executable part of conditional comments (/*! ... */ and /*M! ... */),
// because the server runs them. It is conservative: a stream it cannot
// follow is refused. It cannot see a table name qualified with another
// database (`other`.`t`), so only files written by athena backup are
// supported. The error names the line and the kind of statement, never the
// file's content.
func scanDumpForSwitching(r io.Reader) error {
	br := bufio.NewReaderSize(r, 64*1024)
	const (
		code = iota
		single
		double
		backtick
		lineComment
		blockComment
	)
	state := code
	conditional := false
	line := 1
	var last byte
	var word []byte
	// first, prev and prev2 are the statement's first word and the two
	// words before the one being read, upper-cased.
	var first, prev, prev2 string
	refuse := func(what string) error {
		return fmt.Errorf("line %d holds %s, which would act outside the workspace database", line, what)
	}
	// delimActive is set while reading the rest of a DELIMITER line; only
	// ; and ;; are accepted, because any other terminator hides the next
	// statement's first word from this scan.
	delimActive := false
	var delimArg []byte
	finishDelim := func() error {
		delimActive = false
		a := string(delimArg)
		delimArg = delimArg[:0]
		first, prev, prev2 = "", "", ""
		if a != ";" && a != ";;" {
			return refuse("a DELIMITER other than ; or ;;")
		}
		return nil
	}
	endWord := func() error {
		if len(word) == 0 {
			return nil
		}
		w := upperASCII(word)
		word = word[:0]
		if first == "" {
			first = w
			switch w {
			case "USE", "CONNECT", "SOURCE":
				return refuse("a " + w + " statement")
			case "DELIMITER":
				delimActive = true
				return nil
			}
		}
		if w == "DATABASE" || w == "SCHEMA" {
			switch {
			case prev == "CREATE" || prev == "DROP" || prev == "ALTER":
				return refuse(prev + " " + w)
			case prev == "REPLACE" && prev2 == "OR":
				return refuse("CREATE OR REPLACE " + w)
			}
		}
		prev2, prev = prev, w
		return nil
	}
	endStatement := func() {
		first, prev, prev2 = "", "", ""
	}
	for {
		c, err := br.ReadByte()
		if err != nil {
			if errors.Is(err, io.EOF) {
				if state == single || state == double || state == backtick || state == blockComment {
					return errors.New("the file ends inside a quoted string or comment; refusing")
				}
				if err := endWord(); err != nil {
					return err
				}
				if delimActive {
					return finishDelim()
				}
				return nil
			}
			return err
		}
		before := last
		last = c
		if c == '\n' {
			line++
		}
		switch state {
		case single, double, backtick:
			quote := map[int]byte{single: '\'', double: '"', backtick: '`'}[state]
			if c == '\\' && state != backtick {
				if n, err := br.ReadByte(); err == nil && n == '\n' {
					line++
				}
				continue
			}
			if c == quote {
				state = code
			}
		case lineComment:
			if c == '\n' {
				state = code
			}
		case blockComment:
			if c == '*' {
				if n, err := br.Peek(1); err == nil && n[0] == '/' {
					br.ReadByte()
					state = code
				}
			}
		default:
			if isWordByte(c) {
				if delimActive {
					delimArg = append(delimArg, c)
					continue
				}
				word = append(word, c)
				continue
			}
			if err := endWord(); err != nil {
				return err
			}
			if delimActive {
				switch c {
				case '\n':
					if err := finishDelim(); err != nil {
						return err
					}
				case ' ', '\t', '\r':
				default:
					delimArg = append(delimArg, c)
				}
				continue
			}
			switch c {
			case '\'':
				state = single
			case '"':
				state = double
			case '`':
				state = backtick
			case ';':
				endStatement()
			case '#':
				state = lineComment
			case '-':
				if n, err := br.Peek(1); err == nil && before == '-' && (n[0] == ' ' || n[0] == '\t' || n[0] == '\n' || n[0] == '\r') {
					state = lineComment
				}
			case '/':
				n, err := br.Peek(1)
				if err != nil || n[0] != '*' {
					continue
				}
				br.ReadByte()
				if m, err := br.Peek(2); err == nil && (m[0] == '!' || (m[0] == 'M' && m[1] == '!')) {
					// Conditional comment: the server executes what is
					// inside, so read it as code up to its closing */.
					for {
						b, err := br.Peek(1)
						if err != nil || !(b[0] == 'M' || b[0] == '!' || (b[0] >= '0' && b[0] <= '9')) {
							break
						}
						br.ReadByte()
					}
					conditional = true
				} else {
					state = blockComment
				}
			case '*':
				if n, err := br.Peek(1); err == nil && n[0] == '/' && conditional {
					br.ReadByte()
					conditional = false
				}
			case '\\':
				n, err := br.Peek(1)
				if err != nil {
					return refuse("a trailing backslash")
				}
				if isWordByte(n[0]) && !(n[0] >= '0' && n[0] <= '9') || n[0] == '!' || n[0] == '.' || n[0] == '#' || n[0] == '?' || n[0] == '(' {
					return refuse(`a client command (\` + string(n[0]) + ")")
				}
			}
		}
	}
}

func isWordByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '$'
}

func upperASCII(b []byte) string {
	out := make([]byte, len(b))
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		out[i] = c
	}
	return string(out)
}
