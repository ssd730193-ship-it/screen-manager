package screen

import (
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrConflict  = errors.New("screen has changed")
	ErrNotFound  = errors.New("screen or version not found")
	ErrSlugTaken = errors.New("slug already exists")
	ErrInvalid   = errors.New("invalid slug or components")
)

const historyLimit = 10

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

type Component struct {
	Type     string `json:"type" bson:"type"`
	Text     string `json:"text" bson:"text"`
	URL      string `json:"url,omitempty" bson:"url,omitempty"`
	ImageURL string `json:"imageUrl,omitempty" bson:"imageUrl,omitempty"`
}

type Version struct {
	Number      int64       `json:"version" bson:"version"`
	PublishedAt time.Time   `json:"publishedAt" bson:"published_at"`
	Components  []Component `json:"components" bson:"components"`
}

type Screen struct {
	ID         string      `json:"id" bson:"_id"`
	Owner      string      `json:"-" bson:"owner"`
	Slug       string      `json:"slug" bson:"slug"`
	Revision   int64       `json:"revision" bson:"revision"`
	Components []Component `json:"components" bson:"components"`
	Versions   []Version   `json:"-" bson:"versions"`
}

func New(owner, slug string, components []Component) (*Screen, error) {
	if len(slug) > 64 || !slugPattern.MatchString(slug) {
		return nil, ErrInvalid
	}
	s := &Screen{Owner: owner, Slug: slug, Revision: 1, Versions: []Version{}}
	if err := s.Edit(components); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Screen) Edit(components []Component) error {
	if len(components) == 0 || len(components) > 30 {
		return ErrInvalid
	}
	for _, c := range components {
		if !c.valid() {
			return ErrInvalid
		}
	}
	s.Components = components
	return nil
}

func (c Component) valid() bool {
	if strings.TrimSpace(c.Text) == "" || utf8.RuneCountInString(c.Text) > 500 {
		return false
	}
	switch c.Type {
	case "text":
		return c.URL == "" && c.ImageURL == ""
	case "button":
		return validLink(c.URL) && c.ImageURL == ""
	case "banner":
		return validLink(c.ImageURL) && (c.URL == "" || validLink(c.URL))
	default:
		return false
	}
}

func validLink(raw string) bool {
	if raw == "" || len(raw) > 2048 || strings.ContainsAny(raw, " \\") {
		return false
	}
	u, err := url.ParseRequestURI(raw)
	if err != nil {
		return false
	}
	if strings.HasPrefix(raw, "/") {
		return !strings.HasPrefix(raw, "//")
	}
	return u.Scheme == "https" && u.Hostname() != "" && u.User == nil
}

// Первая версия в списке всегда доступна клиентам. Правки черновика её не меняют.
func (s *Screen) Publish() {
	number := int64(1)
	if len(s.Versions) > 0 {
		number = s.Versions[0].Number + 1
	}
	v := Version{
		Number:      number,
		PublishedAt: time.Now().UTC().Truncate(time.Millisecond),
		Components:  slices.Clone(s.Components),
	}
	s.Versions = append([]Version{v}, s.Versions...)
	if len(s.Versions) > historyLimit {
		s.Versions = s.Versions[:historyLimit]
	}
}

// Восстановление меняет только черновик. Для показа клиентам нужна публикация.
func (s *Screen) Restore(number int64) error {
	for _, v := range s.Versions {
		if v.Number == number {
			s.Components = slices.Clone(v.Components)
			return nil
		}
	}
	return ErrNotFound
}
