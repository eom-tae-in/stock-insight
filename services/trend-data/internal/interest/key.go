// Package interest는 관심도 시계열의 키와, 공급원과 저장소가 함께 쓰는 모양을 정한다.
package interest

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// 공급원.
const (
	Naver  = "NAVER"
	Google = "GOOGLE"
)

const (
	all           = "all"
	maxKeyword    = 100
	maxKeyLength  = 300 // 약속서의 SeriesKey
	oldestAgeCode = 11
)

// ErrKey는 시계열 키를 만들 수 없는 입력이다.
var ErrKey = errors.New("시계열 키를 만들 수 없다")

var (
	devices = []string{all, "pc", "mo"}
	genders = []string{all, "m", "f"}
	// Google은 지역 9곳만 받는다. WW는 전 세계다(ADR-0008).
	geos = []string{"WW", "US", "CA", "GB", "DE", "FR", "IT", "JP", "KR"}
)

// Key는 시계열 하나를 가리킨다. Device, Gender, Ages는 네이버에만, Geo는 Google에만 있다.
type Key struct {
	Provider       string
	Keyword        string
	Device, Gender string
	Ages           []string // 비어 있으면 전체
	Geo            string
}

// NewNaver는 입력을 정리해 네이버 키를 만든다.
func NewNaver(keyword, device, gender string, ages []string) (Key, error) {
	ages = slices.Clone(ages)
	for _, age := range ages {
		code, err := strconv.Atoi(age)
		if err != nil || code < 1 || code > oldestAgeCode || strconv.Itoa(code) != age {
			return Key{}, ErrKey
		}
	}
	slices.SortFunc(ages, func(a, b string) int { return number(a) - number(b) })
	if len(slices.Compact(slices.Clone(ages))) != len(ages) || !slices.Contains(devices, device) || !slices.Contains(genders, gender) {
		return Key{}, ErrKey
	}
	return finish(Key{Provider: Naver, Keyword: clean(keyword), Device: device, Gender: gender, Ages: ages})
}

// NewGoogle은 입력을 정리해 Google 키를 만든다.
func NewGoogle(keyword, geo string) (Key, error) {
	if !slices.Contains(geos, geo) {
		return Key{}, ErrKey
	}
	// SerpApi는 쉼표로 여러 검색어를 나눈다. 그대로 보내면 다른 검색어와 비교한 값이 온다.
	keyword = strings.ReplaceAll(clean(keyword), ",", " ")
	return finish(Key{Provider: Google, Keyword: clean(keyword), Geo: geo})
}

func finish(key Key) (Key, error) {
	length := utf8.RuneCountInString(key.Keyword)
	if length < 1 || length > maxKeyword ||
		strings.ContainsFunc(key.Keyword, unicode.IsControl) || utf8.RuneCountInString(key.String()) > maxKeyLength {
		return Key{}, ErrKey
	}
	return key, nil
}

// clean은 전각을 반각으로, 영문을 소문자로 바꾸고 빈칸을 하나로 줄인다. 깨진 글자가 있으면 빈 말이다.
func clean(keyword string) string {
	if !utf8.ValidString(keyword) {
		return ""
	}
	keyword = norm.NFKC.String(strings.ToLower(norm.NFKC.String(keyword)))
	return strings.Join(strings.Fields(keyword), " ")
}

var (
	escaper   = strings.NewReplacer("%", "%25", "|", "%7C")
	unescaper = strings.NewReplacer("%25", "%", "%7C", "|")
)

// String은 ADR-0006의 모양이다.
func (k Key) String() string {
	keyword := escaper.Replace(k.Keyword)
	if k.Provider == Google {
		return "google|" + keyword + "|geo=" + k.Geo + "|type=web"
	}
	ages := all
	if len(k.Ages) > 0 {
		ages = strings.Join(k.Ages, ",")
	}
	return "naver|" + keyword + "|device=" + k.Device + "|gender=" + k.Gender + "|age=" + ages
}

// Parse는 이 서비스가 만들 수 있는 키만 읽는다.
func Parse(text string) (Key, error) {
	parts := strings.Split(text, "|")
	var key Key
	err := ErrKey
	switch {
	case len(parts) == 5 && parts[0] == "naver":
		var ages []string
		if age := strings.TrimPrefix(parts[4], "age="); age != all {
			ages = strings.Split(age, ",")
		}
		key, err = NewNaver(unescaper.Replace(parts[1]),
			strings.TrimPrefix(parts[2], "device="), strings.TrimPrefix(parts[3], "gender="), ages)
	case len(parts) == 4 && parts[0] == "google":
		key, err = NewGoogle(unescaper.Replace(parts[1]), strings.TrimPrefix(parts[2], "geo="))
	}
	if err != nil || key.String() != text {
		return Key{}, ErrKey
	}
	return key, nil
}

func number(text string) int {
	value, _ := strconv.Atoi(text)
	return value
}
