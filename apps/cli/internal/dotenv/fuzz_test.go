package dotenv

import (
	"maps"
	"testing"
)

// Any .env file is read or refused; what's read is written so that it reads
// back the same.
func FuzzParse(f *testing.F) {
	f.Add("A=1\nexport B='x\ny'\nC=\"\\$\\n\"\n# c\n")
	f.Add("A='\n")
	f.Add("A=\r\n")
	f.Fuzz(func(t *testing.T, content string) {
		vars, err := Parse(content)
		if err != nil {
			return
		}
		again, err := Parse(Format(vars))
		if err != nil || !maps.Equal(vars, again) {
			t.Fatalf("%q was written as %q, which reads as %q (%v)", vars, Format(vars), again, err)
		}
	})
}
