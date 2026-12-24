package messaging

import (
	"errors"
	"reflect"
	"testing"

	"github.com/eom-tae-in/stock-insight/services/insight/internal/store"
)

// 끝난 찾기는 관심도가 바뀌었을 때만 다시 계산한다.
func TestToChange(t *testing.T) {
	for _, test := range []struct {
		kind, data string
		want       store.Change
	}{
		{interestUpdated, `{"series_key":"naver|a"}`, store.Change{Keys: []string{"naver|a"}, Interest: true}},
		{splitDetected, `{"series_key":"KR|1"}`, store.Change{Keys: []string{"KR|1"}}},
		{pricesUpdated, `{"market":"US","all_series":false,"series_keys":["US|A"]}`, store.Change{Keys: []string{"US|A"}}},
		{pricesUpdated, `{"market":"KR","all_series":true}`, store.Change{All: "KR"}},
	} {
		if got, err := toChange(test.kind, []byte(test.data)); err != nil || !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s %s = %+v, %v", test.kind, test.data, got, err)
		}
	}
	for _, bad := range [][2]string{
		{interestUpdated, `{}`}, {pricesUpdated, `{"all_series":true,"market":"JP"}`}, {pricesUpdated, `[]`}, {"other", `{}`},
	} {
		if _, err := toChange(bad[0], []byte(bad[1])); !errors.Is(err, errInvalid) {
			t.Errorf("%v = %v", bad, err)
		}
	}
}
