package nearby

import "testing"

func TestServiceAddress(t *testing.T) {
	if serviceAddress("Woody-192-168-1-20") != "https://192.168.1.20:47731" {
		t.Fatal("valid service missing")
	}
	for _, s := range []string{"Woody-127-0-0-1", "Woody-100-64-0-2", "Woody-192-168-1-20:22", "Woody-8-8-8-8", "Other-10-0-0-1", "Woody-example-org", "Woody-169-254-169-254"} {
		if serviceAddress(s) != "" {
			t.Fatal(s)
		}
	}
}
