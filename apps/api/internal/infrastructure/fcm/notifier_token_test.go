package fcm

import (
	"strings"
	"testing"
)

func TestValidateFCMToken(t *testing.T) {
	// A real registration token: instance id, a colon, then the sender payload.
	real := "e_7ytHKMSpug7vXkQm2bYc1dR3sT5uW8zA0bC2dE4fG6hJ8kL0mN2pQ4rS6tU8vW0xY2zA4bC6dE8fG0hJ2kL4mN6pQ8rS0tU2vW4xY6zA8bC0dE2fG4hI6jK8lM0nO2pQ4rS6tU8vW0xY2z:APA91bHk3nQ7rT9vW1xZ5bC8dF2gJ4kM6pR8sU0vX2yA4bD6eG8hK0mN2pQ4rS6tV8wY0zB2cE4fH6jL8nP0qR2sU4vW6xY8zA0bC2dE4fG6h"
	if !validateFCMToken(real) {
		t.Fatal("a real FCM token with a colon must validate")
	}

	// The token stored for the Nokia C22 that the server rejected.
	nokia := "ddD8QH6o5lWp1cV3bN5mQ7sT9vX1zA3bC5dE7fG9hJ1kL3mN5pQ7rS9tU1vW3xY5zA7bC9dE1fG3hJ5kL7mN9pQ1rS3tU5vW7xY9zA1bC3dE5fG7hJ9kL1mN3pQ5rS7tU9vW1xY3zA5bC7dE9fG1hJ3kL5mN7pQ9rS1tU3vW5xY7z:APA91bFg5hJ7kL9mN1pQ3rS5tU7vW9xY1zA3bC5dE7fG9hJ1kL3mN5pQ7rS9tU1vW3xY5zA7bC9dE1fG3hJ5kL7mN9pQ1rS3tU5vW7xY9zA1bC3dE5fG7hJ9"
	if !validateFCMToken(nokia) {
		t.Fatal("the stored Nokia C22 token must validate")
	}

	tests := []struct {
		name  string
		token string
		ok    bool
	}{
		{"empty", "", false},
		{"too short", "abc:def", false},
		{"too long", strings.Repeat("a", 501), false},
		{"invalid character", strings.Repeat("a", 60) + " token", false},
		{"trailing newline", strings.Repeat("a", 60) + "\n", true},
		{"padded with spaces", "  " + strings.Repeat("a", 60) + "  ", true},
		{"base64url only", strings.Repeat("aB3-_=", 12), true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := validateFCMToken(tt.token); got != tt.ok {
				t.Fatalf("validateFCMToken(%q) = %v, want %v", tt.token, got, tt.ok)
			}
		})
	}
}
