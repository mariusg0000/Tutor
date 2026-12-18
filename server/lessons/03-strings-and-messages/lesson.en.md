# Build messages with text

## Goals
- Understand strings, quotation marks, and string variables.
- Combine strings with concatenation.
- Distinguish strings from numbers and variable names.
- Print a message assembled from variables.

## Concepts
- Strings
- Quotation marks
- String concatenation
- Value types

## Learning Path
### Step 1 — Learn how Python recognizes text
**Explanation:** A string is a text value surrounded by matching single or double quotation marks. In `animal = "otter"`, the unquoted `animal` is a variable name and the quoted `"otter"` is the text stored in it; writing `otter` without quotation marks would ask Python for a variable with that name.
**Task:** Compare `animal`, `"animal"`, and `"otter"`, and explain which are a variable name and literal text values.
**Checkpoint:** The learner explains why text values need matching quotation marks and why a variable reference does not use them.
**Hint:** Quotation marks mean “use these characters as text”; no quotation marks mean “look up this name.”

### Step 2 — Learn how strings join
**Explanation:** With strings, `+` means concatenation: it joins text pieces in order instead of performing arithmetic. Python adds no spaces automatically, so a needed space or punctuation mark must be included inside a string piece.
**Task:** Predict the exact result of `"red" + " " + "kite"` and compare it with `"red" + "kite"`.
**Checkpoint:** The learner predicts both strings exactly and identifies where the visible space comes from.
**Hint:** Inspect every character between the quotation marks, including blank spaces.

### Step 3 — Learn that similar-looking values can have different types
**Explanation:** `"8"` is a one-character string, while `8` is a number. They may look similar in output, but only the number participates in arithmetic and only the string directly joins with other strings.
**Task:** Explain how Python would classify `"12"` and `12`, and predict which one can be added numerically to `3`.
**Checkpoint:** The learner distinguishes the two value types and connects the distinction to quotation marks.
**Hint:** Look at the notation, not only at the visible digits.

### Step 4 — Apply string variables
**Explanation:** Several clearly named variables can hold separate details that will later become one message.
**Task:** Create text variables for a character's name, favorite activity, and home place, then inspect their types.
**Checkpoint:** All three variables exist with string values chosen by the learner.
**Hint:** Put matching quotation marks around each text value, but not around the variable names.

### Step 5 — Apply concatenation to build a message
**Explanation:** A full sentence can alternate stored string variables with short literal strings containing spaces and punctuation.
**Task:** Build and store one readable sentence that introduces the character using all three variables.
**Checkpoint:** The stored sentence includes every detail with correct spacing and punctuation.
**Hint:** Assemble the expression one piece at a time and inspect the exact beginning and ending of each quoted piece.

### Step 6 — Compare types and print the result
**Explanation:** Inspecting a numeric-looking string beside a real number reinforces that quotation marks determine the type, while printing the finished sentence communicates the result.
**Task:** Create the same digits once as a string and once as a number, inspect both, then print the completed character message.
**Checkpoint:** Variables shows different types for the two digit values, and the Console displays one clear complete sentence.
**Hint:** Use quotation marks for one digit value but not the other, then print the variable that stores the full sentence.

## Starter Code
```python
# Create a character and introduce them.
```

## Completion Criteria
- Explain strings, quotation marks, variable references, concatenation, and value types
- Store at least three text values
- Join strings with the + operator using correct spacing
- Create both a numeric-looking string and an actual number
- Print one complete message assembled from variables

## Tutor Guidance
Teach Steps 1–3 as an interactive comparison of notation and behavior before asking the learner to build anything. Use short examples distinct from the character task and have the learner predict exact characters and types. In Steps 4–6, preserve the learner's creative choices and let them type the code. Verify with read_code, run_code, Variables, and Console output; when spacing is wrong, help the learner inspect string boundaries instead of rewriting the expression.
