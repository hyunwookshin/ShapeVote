# shapevote: choosing variable names by vote for code compression

Code compresses better when similar pieces of it are identical. This tool minifies a Go package, then picks variable
names across the code so that similar pieces match more often.

To evaluate ShapeVote on your own code, run the tool. It reports compressed sizes using original names, first-use names,
and voted names.

The output is still working Go source, which means that, although harder to read, it can be compiled or imported
by other Go packages.

Go is used here as a test bed because it makes the idea easy to check. This is not a suggestion to ship code this way.

## Example

These two functions do nearly the same thing (`examples/before/basket`). Naming variables in order of first use gives:

```go
func Total(A[]Line)(int,error){if len(A)==0{return 0,errEmpty}
B:=0
for _,C:=range A{if C.Count<0{return 0,fmt.Errorf("bad count for %s",C.Name)}

func Discounted(A int,B[]Line)(int,error){if len(B)==0{return 0,errEmpty}
C:=0
for _,D:=range B{if D.Count<0{return 0,fmt.Errorf("bad count for %s",D.Name)}
```

The extra parameter in the second function shifts every name, so the lines no longer match. Voting lines them up:

```go
func Total(B[]Line)(int,error){if len(B)==0{return 0,errEmpty}
C:=0
for _,D:=range B{if D.Count<0{return 0,fmt.Errorf("bad count for %s",D.Name)}

func Discounted(A int,B[]Line)(int,error){if len(B)==0{return 0,errEmpty}
C:=0
for _,D:=range B{if D.Count<0{return 0,fmt.Errorf("bad count for %s",D.Name)}
```

## How to try

Needs Go 1.25 or later.

    go build
    ./shapevote examples/before/basket
    ./shapevote -o /tmp/basket examples/before/basket    # also write the renamed package
    ./shapevote -target gzip path/to/package

The output directory given to `-o` must not already exist. Otherwise, running it twice gives an error.

To test, the dependencies must be downloaded first
(`go mod download` in its module). Large packages can take a minute to run.

## ShapeVote's ingredients:

- Sliding windows of 2, 3, 4, 6, 9 and 14 tokens
- Numbered slots in place of variable names
- Votes from windows with the same shape
- One exact assignment of names per function
- Up to 8 passes, keeping the smallest result

## How it works

Shapes are essentially code expressions that are considered identical if the only difference is the variable names
(and formatting). 

1. **Shape Discovery.** Take every run of 2, 3, 4, 6, 9 and 14 tokens, and replace its variables with numbered slots. Keep
   the shapes that appear at least twice.
2. **Voting.** For each function, every other run with the same shape votes for the name it uses in each slot. Common
   names get slightly more weight, and longer names are penalized, with weights adjustable in the code.
3. **Algorithm.** Each function takes the one-to-one choice of names with the highest total voting score. This is the
   assignment problem, solved exactly with the Hungarian algorithm. It maximizes the voting score, not the compressed
   size directly.
4. **Repeat** for up to 8 passes or until no name changes. Compress once per pass and keep the smallest.

For gzip, only matches within a 32 KB window count, because gzip cannot look back further. For Brotli, ShapeVote
imposes no explicit reach limit.

The algorithm is in [`vote/vote.go`](vote/vote.go) and knows nothing about Go, so it could be used for other languages.
[`gosrc`](gosrc) finds the names that are safe to change.

### Full Pseudocode

```
INPUT
    Minified source code with renamable variables identified

WINDOW_SIZES = [2, 3, 4, 6, 9, 14]
MAX_PASSES   = 8
REACH        = 32 KB for gzip, no explicit reach limit for Brotli

Assign initial variable names in order of first use.

# 1. Discover matching code shapes

For each window size:
    Slide a window across the source tokens.
    Replace renamable variables with numbered slots.
    Group windows with identical shapes.

    Discard shapes that occur only once.

# 2. Vote on variable names

Repeat for up to MAX_PASSES:

    For each function F:
        Initialize an empty voting matrix.

        For each matching window W in F:
            For each variable V occupying slot S in W:
                For each candidate name N:

                    Count matching windows that:
                        - Have the same shape as W
                        - Use name N in slot S
                        - Are within REACH
                        - Do not reference variables belonging to F

                    Let C be this count.

                    If C > 0:
                        votes[V, N] += 1 + 0.3 * log2(C)

        For each variable V and candidate name N:
            Penalize longer names:
                votes[V, N] -= 2 * uses(V) * (length(N) - 1)

            If N conflicts with a name outside F:
                votes[V, N] = -infinity

        Assign distinct names to all variables in F,
        maximizing their combined votes using
        the Hungarian algorithm.

    # 3. Evaluate the result

    Compress the entire source and record its size.
    Save the naming arrangement if it produces
    the smallest compressed size so far.

    Stop early if no variable names changed.

OUTPUT
    The source with the best recorded naming arrangement.
```

## Limitations

- Limited to variables, constants and labels inside functions. `-private` also shortens unexported names, which
  saves more but breaks code that looks up its own names at run time.
- After renaming, the tool type-checks the result and confirms that every name still refers to the same thing. That does
  not cover code that reads its own source files or line numbers.
- It handles one package at a time, only the files built on the local platform, and no cgo.
- ShapeVote relies on recurring code patterns to generate votes.

## Related work

Renaming to help compression is an old idea. The closest and most relevant work:

### How this relates to Takumi

- [Takumi](https://github.com/kane50613/takumi) renames WebAssembly locals using the same core idea: give a variable the
name that similar code uses elsewhere. It was public first (December 2026). ShapeVote was developed separately, for
source code.

### Other works

- [Cooper and McIntosh (1999)](https://web.cs.ucla.edu/~palsberg/course/cs239/S04/papers/CooperMcIntosh99.pdf) recolor
  registers in machine code, one live range at a time, so that similar instructions become identical.
- [Ros and Sutton (2005)](https://doi.org/10.1145/1086297.1086311) renumber registers across a whole program, using counts
  from matching instructions, so that similar instructions differ in fewer bits.
- [Baker (1996)](https://www.sciencedirect.com/science/article/pii/S0022000096900033) formalized matching code that is the
  same except for its names.
- [Shader Minifier](https://github.com/laurentlb/shader-minifier) picks names one at a time from the characters around
  each use.
- [shibomi](https://github.com/uhyo/shibomi) searches for names using estimated compressed size, primarily for JavaScript

## License

[MIT](LICENSE)

## Citation

Hyunwook Shin. ShapeVote.
https://doi.org/10.5281/zenodo.25776712
