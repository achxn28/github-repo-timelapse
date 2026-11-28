package gitstore

import (
	"strings"
	"testing"
)

func TestParseIdentifier(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"owner/repository", "owner/repository"},
		{"https://github.com/owner/repository", "owner/repository"},
		{"https://github.com/owner/repository.git", "owner/repository"},
		{" https://GitHub.com/Some-Owner/My_repo.GIT\n", "some-owner/my_repo"},
		{"a/.github", "a/.github"},
	}
	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			id, err := ParseIdentifier(test.input)
			if err != nil {
				t.Fatal(err)
			}
			if got := id.String(); got != test.want {
				t.Fatalf("identifier = %q, want %q", got, test.want)
			}
			if got, want := id.cloneURL(), "https://github.com/"+test.want+".git"; got != want {
				t.Fatalf("clone URL = %q, want %q", got, want)
			}
		})
	}
}

func TestParseIdentifierRejectsInvalidInput(t *testing.T) {
	for _, input := range []string{
		"", "owner", "/owner/repository", "./owner/repository", "../repo", "owner/..",
		"owner/repository/", "owner/repository;echo", "owner/repo name", "owner/repo%2Fname",
		"-owner/repository", "owner-/repository", "owKner/repository", strings.Repeat("a", 40) + "/repo",
		"owner/" + strings.Repeat("a", 101), "git@github.com:owner/repository.git",
		"http://github.com/owner/repository", "file:///owner/repository", "https://github.com.example/owner/repository",
		"https://github.com@elsewhere.example/owner/repository", "https://anyone@github.com/owner/repository",
		"https://github.com:443/owner/repository", "https://github.com//owner/repository",
		"https://github.com/owner/repository?", "https://github.com/owner/repository#",
		"https://github.com/owner/repository/tree/main", "https://github.com/owner/.git",
	} {
		t.Run(input, func(t *testing.T) {
			if id, err := ParseIdentifier(input); err == nil {
				t.Fatalf("accepted %q as %s", input, id)
			}
		})
	}
}
