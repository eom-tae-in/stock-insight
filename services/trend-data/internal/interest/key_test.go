package interest

import (
	"strings"
	"testing"
)

func TestKeys(t *testing.T) {
	naver := func(keyword, device, gender string, ages ...string) func() (Key, error) {
		return func() (Key, error) { return NewNaver(keyword, device, gender, ages) }
	}
	google := func(keyword, geo string) func() (Key, error) {
		return func() (Key, error) { return NewGoogle(keyword, geo) }
	}
	tests := []struct {
		name string
		make func() (Key, error)
		want string // 비어 있으면 만들 수 없다
	}{
		{"ADR의 예", naver("반도체", "all", "all"), "naver|반도체|device=all|gender=all|age=all"},
		{"ADR의 Google 예", google("nvidia", "US"), "google|nvidia|geo=US|type=web"},
		{"공백과 전각과 대문자", naver("  ＳＫ　 Hynix\t주가 ", "all", "all"), "naver|sk hynix 주가|device=all|gender=all|age=all"},
		{"나눠 쓴 한글도 같은 키", naver("\u1107\u1161\u11ab", "all", "all"), "naver|반|device=all|gender=all|age=all"},
		{"띄어쓰기가 다르면 다른 키", naver("삼성 전자", "pc", "f"), "naver|삼성 전자|device=pc|gender=f|age=all"},
		{"연령은 번호순", naver("a", "mo", "m", "11", "2", "1"), "naver|a|device=mo|gender=m|age=1,2,11"},
		{"구분 글자", naver("a|b%7C", "all", "all"), "naver|a%7Cb%257c|device=all|gender=all|age=all"},
		{"Google의 쉼표", google("a,b， c", "WW"), "google|a b c|geo=WW|type=web"},
		{"빈 검색어", naver(" 　", "all", "all"), ""},
		{"쉼표뿐인 검색어", google(",", "US"), ""},
		{"긴 검색어", naver(strings.Repeat("가", 101), "all", "all"), ""},
		{"바꾸면 너무 긴 키", naver(strings.Repeat("%", 100), "all", "all"), ""},
		{"제어 문자", naver("a\x00b", "all", "all"), ""},
		{"깨진 글자", naver("a\xff", "all", "all"), ""},
		{"없는 기기", naver("a", "tv", "all"), ""},
		{"없는 연령", naver("a", "all", "all", "12"), ""},
		{"같은 연령 두 번", naver("a", "all", "all", "1", "1"), ""},
		{"받지 않는 지역", google("a", "CN"), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key, err := tt.make()
			if tt.want == "" {
				if err == nil {
					t.Fatalf("%s를 만들었다", key)
				}
				return
			}
			if err != nil || key.String() != tt.want {
				t.Fatalf("key = %s, err = %v, want %s", key, err, tt.want)
			}
			parsed, err := Parse(tt.want)
			if err != nil || parsed.String() != tt.want || parsed.Keyword != key.Keyword {
				t.Errorf("다시 읽은 키 %+v, err = %v", parsed, err)
			}
		})
	}
}

func TestParseRefusesForeignKeys(t *testing.T) {
	for _, text := range []string{
		"", "US|NVDA", "naver|반도체", "naver|NVIDIA|device=all|gender=all|age=all", "naver| a|device=all|gender=all|age=all",
		"naver|a|all|all|all", "naver|a|device=all|gender=all|age=", "naver|a|device=all|gender=all|age=2,1",
		"naver|a|device=all|gender=all|age=01", "naver|50%|device=all|gender=all|age=all",
		"google|a|geo=US|type=news", "google|a,b|geo=US|type=web", "google|a|geo=XX|type=web",
	} {
		if key, err := Parse(text); err == nil {
			t.Errorf("%q를 %+v로 읽었다", text, key)
		}
	}
}
