package semver_test

import (
	"testing"

	"git.myservermanager.com/varakh/versync/internal/semver"
)

func TestValidate(t *testing.T) {
	tests := []struct {
		in      string
		wantErr bool
	}{
		{in: "1.2.3"},
		{in: "0.0.0"},
		{in: "10.20.30"},
		{in: "v1.2.3", wantErr: true},
		{in: "1.2", wantErr: true},
		{in: "1.2.3-SNAPSHOT"},
		{in: "1.2.3-rc.1"},
		{in: "1.2.3-beta-2"},
		{in: "1.2.3-", wantErr: true},
		{in: "1.2.3--x", wantErr: true},
		{in: "1.2.3-.x", wantErr: true},
		{in: "1.2.3-a b", wantErr: true},
		{in: "1.2.3+build", wantErr: true},
		{in: "1.2.3-a+build", wantErr: true},
		{in: "", wantErr: true},
		{in: "1.2.99999999999999999999", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			if err := (semver.Scheme{}).Validate(tt.in); (err != nil) != tt.wantErr {
				t.Errorf("Validate(%q) error = %v, wantErr %v", tt.in, err, tt.wantErr)
			}
		})
	}
}

func TestBump(t *testing.T) {
	tests := []struct {
		version, step string
		want          string
		wantErr       bool
	}{
		{version: "1.9.9", step: "patch", want: "1.9.10"},
		{version: "1.9.9", step: "minor", want: "1.10.0"},
		{version: "1.9.9", step: "major", want: "2.0.0"},
		{version: "1.9.9-SNAPSHOT", step: "patch", want: "1.9.10-SNAPSHOT"},
		{version: "1.9.9-rc.1", step: "minor", want: "1.10.0-rc.1"},
		{version: "1.9.9-BETA", step: "major", want: "2.0.0-BETA"},
		{version: "1.9.9", step: "build", wantErr: true},
		{version: "v1.9.9", step: "patch", wantErr: true},
		{version: "1.2.9223372036854775807", step: "patch", wantErr: true},
		{version: "1.9223372036854775807.3", step: "minor", wantErr: true},
		{version: "9223372036854775807.2.3", step: "major", wantErr: true},
		{version: "1.9223372036854775807.3", step: "patch", want: "1.9223372036854775807.4"},
	}
	for _, tt := range tests {
		t.Run(tt.version+" "+tt.step, func(t *testing.T) {
			got, err := (semver.Scheme{}).Bump(tt.version, tt.step)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Bump(%q, %q) error = %v, wantErr %v", tt.version, tt.step, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("Bump(%q, %q) = %q, want %q", tt.version, tt.step, got, tt.want)
			}
		})
	}
}

func TestStepsAreAccepted(t *testing.T) {
	for _, step := range (semver.Scheme{}).Steps() {
		if _, err := (semver.Scheme{}).Bump("1.2.3", step); err != nil {
			t.Errorf("Bump with step %q: %v", step, err)
		}
	}
}

func FuzzBump(f *testing.F) {
	f.Add("1.2.3", "patch")
	f.Add("0.0.0", "major")
	f.Add("9223372036854775807.0.0", "major")
	f.Fuzz(func(t *testing.T, v, step string) {
		s := semver.Scheme{}
		got, err := s.Bump(v, step)
		if err != nil {
			return
		}
		if err := s.Validate(got); err != nil {
			t.Errorf("Bump(%q, %q) = %q, which is not valid: %v", v, step, got, err)
		}
		if got == v {
			t.Errorf("Bump(%q, %q) did not change the version", v, step)
		}
	})
}

func TestQualify(t *testing.T) {
	tests := []struct {
		version, qualifier string
		want               string
		wantErr            bool
	}{
		{version: "1.2.3", qualifier: "SNAPSHOT", want: "1.2.3-SNAPSHOT"},
		{version: "1.2.3-BETA", qualifier: "rc.1", want: "1.2.3-rc.1"},
		{version: "1.2.3-BETA", qualifier: "BETA", want: "1.2.3-BETA"},
		{version: "1.2.3", qualifier: "beta-2", want: "1.2.3-beta-2"},
		{version: "1.2.3-SNAPSHOT", qualifier: "", want: "1.2.3"},
		{version: "1.2.3", qualifier: "", want: "1.2.3"},
		{version: "1.2.3", qualifier: "-x", wantErr: true},
		{version: "1.2.3", qualifier: "a b", wantErr: true},
		{version: "1.2.3", qualifier: "a+b", wantErr: true},
		{version: "1.2.3", qualifier: "ä", wantErr: true},
		{version: "v1.2.3", qualifier: "SNAPSHOT", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.version+" "+tt.qualifier, func(t *testing.T) {
			got, err := (semver.Scheme{}).Qualify(tt.version, tt.qualifier)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Qualify(%q, %q) error = %v, wantErr %v", tt.version, tt.qualifier, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("Qualify(%q, %q) = %q, want %q", tt.version, tt.qualifier, got, tt.want)
			}
		})
	}
}

func FuzzQualify(f *testing.F) {
	f.Add("1.2.3", "SNAPSHOT")
	f.Add("1.2.3-BETA", "")
	f.Fuzz(func(t *testing.T, v, qualifier string) {
		s := semver.Scheme{}
		got, err := s.Qualify(v, qualifier)
		if err != nil {
			return
		}
		if err := s.Validate(got); err != nil {
			t.Errorf("Qualify(%q, %q) = %q, which is not valid: %v", v, qualifier, got, err)
		}
		plain, err := s.Qualify(got, "")
		if err != nil {
			t.Fatalf("Qualify(%q, \"\") error = %v", got, err)
		}
		again, err := s.Qualify(plain, qualifier)
		if err != nil || again != got {
			t.Errorf("removing and setting %q again on %q gave %q, %v", qualifier, got, again, err)
		}
	})
}
