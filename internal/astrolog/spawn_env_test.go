package astrolog

import (
	"context"
	"os"
	"strings"
	"testing"
)

// withDataDir is a context whose spawns read Astrolog's data, astrolog.as
// included, from dir: the environment of the process with ASTROLOG set to
// dir and the other folder variables Astrolog reads removed, as useDataDir
// does for the whole process.
func withDataDir(ctx context.Context, dir string) context.Context {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if name == "ASTROLOG" || name == "ASTR800" || name == "ASTR" {
			continue
		}
		env = append(env, kv)
	}
	return context.WithValue(ctx, spawnEnvKey{}, append(env, "ASTROLOG="+dir))
}

// A spawn under withDataDir reads that folder's astrolog.as, and one without it
// does not: the seam carries the folder, and nothing else does.
func TestASpawnReadsTheDataDirItsContextCarries(t *testing.T) {
	needAstrolog(t)
	q := newExempt("test: the data folder a context carries", "-qa", "3", "14", "1990", "8:30", "0", "4E54", "52N22", "-v")
	plain, _, err := spawn(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	moved, _, err := spawn(withDataDir(context.Background(), linkedDataDir(t, "-c 3")), q)
	if err != nil {
		t.Fatal(err)
	}
	if moved == plain {
		t.Fatal("a house system set in the carried folder's astrolog.as changed nothing: the folder was not read")
	}
	again, _, err := spawn(context.Background(), q)
	if err != nil || again != plain {
		t.Fatalf("a spawn without the context's folder changed after one with it (%v)", err)
	}
}
