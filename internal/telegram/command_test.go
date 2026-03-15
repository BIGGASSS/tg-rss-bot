package telegram

import "testing"

func TestParseCommand(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    Command
		wantErr string
	}{
		{
			name:  "add",
			input: "/add https://example.com/rss.xml | Example Feed",
			want: Command{
				Name:        "add",
				FeedURL:     "https://example.com/rss.xml",
				DisplayName: "Example Feed",
			},
		},
		{
			name:  "modify with bot suffix",
			input: "/modify@rssbot 12 | https://example.com/new.xml | Renamed Feed",
			want: Command{
				Name:        "modify",
				FeedID:      12,
				FeedURL:     "https://example.com/new.xml",
				DisplayName: "Renamed Feed",
			},
		},
		{
			name:  "latest",
			input: "/latest 7",
			want: Command{
				Name:   "latest",
				FeedID: 7,
			},
		},
		{
			name:    "invalid latest",
			input:   "/latest nope",
			wantErr: "usage: /latest <feed_id>",
		},
		{
			name:    "invalid modify shape",
			input:   "/modify 1 | https://example.com/new.xml",
			wantErr: "usage: /modify <feed_id> | <feed_url> | <display_name>",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ParseCommand(tt.input)
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Fatalf("expected error %q, got %v", tt.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseCommand returned error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("unexpected command: got %+v want %+v", got, tt.want)
			}
		})
	}
}
