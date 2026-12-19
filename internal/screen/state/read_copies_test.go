package state

import (
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"testing"
	"time"
)

// TestEveryReadReturnsACopy holds that nothing read from the statechart can
// change it: for every read method of State, every map, slice and pointer the
// returned value reaches is changed, and every value in them, and the state
// must stay as it was. Each map or slice the reads can reach must be non-empty
// somewhere in the state built here, or the test proves nothing there.
func TestEveryReadReturnsACopy(t *testing.T) {
	build := func() State {
		return steps(fresh(),
			Want{Surface: text, W: 1}, Answer{Surface: text, W: 1, OK: true, Items: []string{"Sun"}, Chart: "c"},
			Want{Surface: text, W: 2}, Answer{Surface: text, W: 2, OK: true, Items: []string{"Sun"}, Chart: "d"},
			Want{Surface: timeline, W: 1}, Answer{Surface: timeline, W: 1, OK: true, Items: []string{"a", "b"}, Chart: "c"},
			DetailsTab{Panel: PanelBodies, Tab: "report"},
			Open{Kind: "x"}, Open{Kind: "y"},
			LeaderArm{Over: 2}, LeaderType{Key: "a"})
	}
	st := reflect.TypeOf(State{})
	reads := 0
	for i := range st.NumMethod() {
		m := st.Method(i)
		if m.Type.NumIn() != 1 || m.Type.NumOut() != 1 {
			continue
		}
		reads++
		s, before := build(), build()
		out := reflect.New(m.Type.Out(0)).Elem()
		out.Set(m.Func.Call([]reflect.Value{reflect.ValueOf(s)})[0])
		d := disturber{full: map[string]bool{}, changed: func() bool { return !reflect.DeepEqual(s, before) }}
		d.walk(out, m.Name+"()")
		if d.leak != "" {
			t.Errorf("%s hands out the state's own %s: changing it changed the state", m.Name, d.leak)
		}
		var empty []string
		for shape, full := range d.full {
			if !full {
				empty = append(empty, shape)
			}
		}
		sort.Strings(empty)
		for _, shape := range empty {
			t.Errorf("%s: %s is empty everywhere in the state built here, so nothing is proved for it", m.Name, shape)
		}
	}
	if reads == 0 {
		t.Fatal("State has no read methods")
	}
}

// disturber changes everything a value reaches, and notes the first change
// that reached the state.
type disturber struct {
	full    map[string]bool // each map or slice by its shape: non-empty somewhere
	changed func() bool
	leak    string
}

var keyOrIndex = regexp.MustCompile(`\[[^]]*\]`)

func (d *disturber) note(path string) {
	if d.leak == "" && d.changed() {
		d.leak = path
	}
}

func (d *disturber) container(v reflect.Value, path string) {
	shape := keyOrIndex.ReplaceAllString(path, "[]")
	d.full[shape] = d.full[shape] || v.Len() > 0
}

func (d *disturber) walk(v reflect.Value, path string) {
	switch v.Kind() {
	case reflect.Map:
		if v.IsNil() {
			d.container(v, path)
			return
		}
		d.container(v, path)
		keys := v.MapKeys()
		sort.Slice(keys, func(i, j int) bool { return fmt.Sprint(keys[i]) < fmt.Sprint(keys[j]) })
		for _, k := range keys {
			at := fmt.Sprintf("%s[%v]", path, k)
			e := reflect.New(v.Type().Elem()).Elem()
			e.Set(v.MapIndex(k))
			d.walk(e, at)
			v.SetMapIndex(k, e)
			d.note(at)
		}
		if len(keys) > 0 {
			v.SetMapIndex(keys[0], reflect.Value{})
			d.note(path)
		}
	case reflect.Slice:
		d.container(v, path)
		for i := range v.Len() {
			d.walk(v.Index(i), fmt.Sprintf("%s[%d]", path, i))
		}
		d.note(path)
	case reflect.Pointer:
		if !v.IsNil() {
			d.walk(v.Elem(), path)
		}
	case reflect.Struct:
		if v.Type() == reflect.TypeOf(time.Time{}) {
			v.Set(reflect.ValueOf(v.Interface().(time.Time).Add(time.Second)))
			d.note(path)
			return
		}
		for i := range v.NumField() {
			if f := v.Field(i); f.CanSet() {
				d.walk(f, path+"."+v.Type().Field(i).Name)
			}
		}
	case reflect.String:
		v.SetString(v.String() + "~")
		d.note(path)
	case reflect.Bool:
		v.SetBool(!v.Bool())
		d.note(path)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(v.Int() + 1)
		d.note(path)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(v.Uint() + 1)
		d.note(path)
	case reflect.Float32, reflect.Float64:
		v.SetFloat(v.Float() + 1)
		d.note(path)
	}
}
