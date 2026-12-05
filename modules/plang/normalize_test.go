package plang

import "testing"

func TestNormalizeSource(t *testing.T) {
	tests := []struct {
		name, lang, first, second string
		equal                     bool
	}{
		{"cpp formatting", "cpp17", "int main(){return 0;}", "int main() {\n // comment\n return /* comment */ 0;\n}", true},
		{"cpp included macros may stringify", "cpp17", "#include \"header.h\"\nS(a+b)", "#include \"header.h\"\nS(a + b)", false},
		{"cpp string", "cpp17", `cout << "hello world";`, `cout << "helloworld";`, false},
		{"cpp comment in string", "cpp17", `cout << "a // b";`, `cout<<"a // b"; // hi`, true},
		{"cpp raw string", "cpp17", `cout<<R"tag(a /* b */)tag";`, `cout << R"tag(a /* b */)tag";`, true},
		{"cpp raw contents", "cpp17", `cout<<R"(a b)";`, `cout<<R"(ab)";`, false},
		{"cpp operators", "cpp17", "a + ++b;", "a++ + b;", false},
		{"cpp token boundary", "cpp17", "long long n;", "longlong n;", false},
		{"cpp preprocessing", "cpp17", "#define X 1\n+2", "#define X 1 +2", false},
		{"cpp macro adjacency", "cpp17", "#define F(x) x\n", "#define F (x) x\n", false},
		{"cpp macro stringification", "cpp17", "#define S(x) #x\nS(a+b)", "#define S(x) #x\nS(a + b)", false},
		{"cpp line macro", "cpp17", "int x=__LINE__;", "\nint x=__LINE__;", false},
		{"cpp literal suffix", "cpp17", `auto a = "x"_s;`, `auto a = "x" _s;`, false},
		{"java formatting", "java25", `class Main{int x=1;}`, `class Main { int x = 1; /* comment */ }`, true},
		{"java string", "java25", `String x="a b";`, `String x="ab";`, false},
		{"java bare carriage return", "java25", "// comment\rint x=1;", "// comment\rint x=2;", false},
		{"go formatting", "go1.25", "package main\nfunc main(){println(1)}", "package main\n\n// comment\nfunc main() { println(1) }", true},
		{"go semicolons", "go1.25", "x := 1\n+2", "x := 1 + 2", false},
		{"python formatting", "python3.13", "if x:\n    print(1)\n", "# comment\nif x :\n    # comment\n    print( 1 ) # comment\n", true},
		{"python indentation", "python3.13", "if x:\n    print(1)\nprint(2)", "if x:\n    print(1)\n    print(2)", false},
		{"python string", "python3.13", `print("a b")`, `print("ab")`, false},
		{"python triple string", "python3.13", "x = '''a\n# b'''", "x='''a\n# b''' # comment", true},
		{"python f-string fallback", "python3.13", `print(f"{x}")`, `print(f"{x}")`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			actual := NormalizeSource(tt.lang, tt.first) == NormalizeSource(tt.lang, tt.second)
			if actual != tt.equal {
				t.Fatalf("normalized equality = %v, want %v", actual, tt.equal)
			}
		})
	}
}
