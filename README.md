# shapevote: choosing variable names by vote for code compression

Compression for code bases can be optimized by altering the code in a way that increases the frequency similar code. This tool first minifies a Go package and picks its
variable names through out the code to maximize the occurence of the similar if not identical lines.

Trying on 30 well-known open source Go packages, this is how much smaller the voted names made the minified source,
compressed with Brotli:

| Compared with | Average | Range |
|---|---|---|
| Original variable names | 9.2% | 4.0% to 12.8% |
| Short names in order of first use (A, B, C, ...) | 3.3% | 1.2% to 7.3% |

The first row is the full saving over plain minified code. Much of it comes from names simply being shorter. The second
row is what voting adds on top of that. The output is still working Go source,
which means, other than readability, can be compiled, or imported
by other Go packages.

Go language is chosen a test bed here due to benefits the language brings for
proof-of-concept validation, but is may not be the way to ship code.

## Potential Usage

The application however goes beyond isolated go-package compression. When deploying
software to edge devices with unreliable network and compute, sending smaller code
artifacts over the wire is crucial. Fully compiled binaries also face compatibility
issues across CPU architectures.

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

| Example | First-use names | Names by vote (ShapeVote) |
|---|---|---|
| `basket` | 301 bytes | 274 bytes |
| `shapes` | 271 bytes | 238 bytes |
| `greet` (nothing similar in it) | 97 bytes | 97 bytes |

Sizes are measured after using the Brotli compressor.

## How to try

Needs Go 1.25 or later.

    go build
    ./shapevote examples/before/basket
    ./shapevote -o /tmp/basket examples/before/basket    # also write the renamed package
    ./shapevote -target gzip path/to/package

To test, the dependencies must be downloaded first
(`go mod download` in its module). Large packages can take a minute to run.

## How it works

Shapes are essentially code expressions that are considered identical if the only difference is the variable names
(and formatting). 

1. **Shape Discovery.** Take every run of 2, 3, 4, 6, 9 and 14 tokens, and replace its variables with numbered slots. Keep
   the shapes that appear at least twice.
2. **Voting.** For each function, every other run with the same shape votes for the name it uses in each slot. Common
   names get slightly more weight, and longer names get smaller weight, which are adjustable.
3. **Algorithm.** The function takes the one-to-one choice of names with the most votes in total. This is the
   assignment problem, solved exactly with the Hungarian algorithm.
4. **Repeat** for up to 8 passes or until no name changes. Compress once per pass and keep the smallest.

For gzip, only matches within 32 KB window, because gzip cannot look back further.

The algorithm is in [`vote/vote.go`](vote/vote.go) and knows nothing about Go, so it could be used for other languages.
[`gosrc`](gosrc) finds the names that are safe to change.

### Full Pseudocode

```
INPUT
    Minified source code with renamable variables identified

WINDOW_SIZES = [2, 3, 4, 6, 9, 14]
MAX_PASSES   = 8
REACH        = 32 KB for gzip, unrestricted for Brotli and xz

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

            Disallow names that conflict with variables outside F:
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
- Not ideal for very small packages that have little code to vote on.

## Related work

Renaming to help compression is an old idea, and this builds on it:

- [Cooper and McIntosh (1999)](https://web.cs.ucla.edu/~palsberg/course/cs239/S04/papers/CooperMcIntosh99.pdf) recolor
  registers in machine code, one live range at a time, so that similar instructions become identical.
- [Ros and Sutton (2005)](https://doi.org/10.1145/1086297.1086311) renumber registers using how often they occur, for a
  specialized compressor.
- [Baker (1996)](https://www.sciencedirect.com/science/article/pii/S0022000096900033) formalized matching code that is the
  same except for its names.
- [Shader Minifier](https://github.com/laurentlb/shader-minifier) picks names one at a time from the characters around
  each use.
- [shibomi](https://github.com/uhyo/shibomi) searches for names using estimated compressed size, primrily for javascript

## License

[MIT](LICENSE)
