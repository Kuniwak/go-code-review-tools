package hint

import "testing"

func TestTestedNames(t *testing.T) {
	testSrc := "package gantt\n\nimport \"testing\"\n\n" +
		"func TestShorten(t *testing.T) {\n\tif shortenSessionID(\"abc\") != \"abc\" {\n\t\tt.Fail()\n\t}\n}\n"

	cases := map[string]struct {
		testSrcs []string
		name     string
		want     bool
	}{
		"referenced identifier is reported tested":     {testSrcs: []string{testSrc}, name: "shortenSessionID", want: true},
		"unreferenced identifier is reported untested": {testSrcs: []string{testSrc}, name: "expandSessionID", want: false},
		"no test sources means nothing is tested":      {testSrcs: nil, name: "shortenSessionID", want: false},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			tested, err := TestedNames(c.testSrcs)
			if err != nil {
				t.Fatalf("TestedNames() error = %v", err)
			}
			if got := tested[c.name]; got != c.want {
				t.Errorf("TestedNames()[%q] = %v, want %v", c.name, got, c.want)
			}
		})
	}
}
