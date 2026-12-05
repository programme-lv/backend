package plang

import "testing"

func TestNormalizeSource(t *testing.T) {
	tests := []struct {
		name, lang, first, second string
		equal                     bool
	}{
		{"cpp formatting", "cpp17", "#include<iostream>\nint main(){return 0;}", "#include <iostream> // header\nint main() {\n // comment\n return /* comment */ 0;\n}", true},
		{"cpp standard io", "cpp17", "#include <bits/stdc++.h>\nusing namespace std;\nint main(){int a,b; cin >> a >> b; cout << a+b << '\\n';}", "#include<bits/stdc++.h>\nusing namespace std;\n// read and print\nint main() {\n    int a, b;\n    cin >> a >> b; // input\n    cout << a + b << '\\n';\n}", true},
		{"cpp included macros may stringify", "cpp17", "#include \"header.h\"\nS(a+b)", "#include \"header.h\"\nS(a + b)", false},
		{"cpp nonstandard angle header fallback", "cpp17", "#include <other.h>\nint x=1;", "#include <other.h>\nint x = 1;", false},
		{"cpp standard macro stringify", "cpp17", "#include <cassert>\nint main(){assert(a+b);}", "#include <cassert>\nint main(){assert(a + b);}", false},
		{"cpp standard macro location", "cpp17", "#include <cassert>\nint main(){assert(a);}", "#include <cassert>\n\nint main(){assert(a);}", false},
		{"cpp macro with comment location", "cpp17", "#include <cassert>\nint main(){assert /* comment */ (a);}", "#include <cassert>\n\nint main(){assert /* comment */ (a);}", false},
		{"cpp nested macro stringify", "cpp17", "#include <cassert>\nint main(){assert(f(1+2));}", "#include <cassert>\nint main(){assert(f(1 + 2));}", false},
		{"cpp potential header macro", "cpp17", "#include <iostream>\nS(a+b);", "#include <iostream>\nS(a + b);", false},
		{"cpp source location", "cpp17", "#include <iostream>\nauto x=std::source_location::current();", "#include <iostream>\n\nauto x=std::source_location::current();", false},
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
