# Calculate with user input

## Goals
- Understand why raw input text must be converted for arithmetic.
- Convert input with int and float.
- Perform calculations with submitted numeric values.
- Recognize and explain invalid numeric input.

## Concepts
- int input
- float input
- Type conversion
- Interactive calculations

## Learning Path
### Step 1 — Learn why input needs conversion
**Explanation:** `input(...)` always returns text, even when the user types digits. Quotation marks are not visible in the submitted answer, but Python still treats it as a string; `int(...)` or `float(...)` converts suitable text into a numeric value that arithmetic can use.
**Task:** Compare the imagined input result `"7"` with the number `7`, and explain why only the converted value can participate in numeric addition.
**Checkpoint:** The learner explains the path from typed digits to input text and then to a usable number.
**Hint:** Input reads characters first; conversion asks Python to interpret those characters as a number.

### Step 2 — Learn int, float, and nested calls
**Explanation:** `int(input("Count: "))` works from the inside out: input asks and returns text, then int converts that text to a whole number. `float(input("Length: "))` follows the same order but accepts a decimal part.
**Task:** Trace both examples from the innermost call outward and decide which conversion fits `4` and which also fits `4.5`.
**Checkpoint:** The learner explains the parentheses and execution order and distinguishes whole-number conversion from decimal-capable conversion.
**Hint:** Start with the innermost parentheses and follow the returned value into the outer function.

### Step 3 — Learn what invalid input means
**Explanation:** Conversion succeeds only when the text has the required numeric form. Text such as `many` cannot become a number, so conversion stops with an error; this is useful evidence about the value Python received, not a failure by the learner.
**Task:** Predict which of `"12"`, `"3.5"`, and `"blue"` int or float can convert, and explain the reason for each prediction.
**Checkpoint:** The learner distinguishes valid whole-number text, decimal text, and nonnumeric text.
**Hint:** Ask whether every character can be interpreted as the kind of number required by the conversion.

### Step 4 — Apply both numeric conversions
**Explanation:** Separate converted inputs can provide a whole-number quantity and a decimal-capable price or measurement for one calculation.
**Task:** Ask for a whole-number quantity with int and a price or measurement with float, storing both results.
**Checkpoint:** After valid submissions, Variables shows both stored values as numbers.
**Hint:** Wrap each input call in the appropriate conversion on the right side of an assignment.

### Step 5 — Calculate and communicate a result
**Explanation:** Once both responses are numeric, arithmetic produces a numeric result that should be stored and printed with an explanatory label.
**Task:** Multiply the two converted values, store the result, predict it, and print it with a clear label.
**Checkpoint:** The stored result and labeled Console answer match the submitted valid values.
**Hint:** Use the converted variable names in the multiplication, not new quoted versions of their values.

### Step 6 — Apply the invalid-input experiment
**Explanation:** Deliberately changing one valid submission to invalid text reveals exactly where conversion protects the later arithmetic.
**Task:** After one successful run, run again with invalid numeric text, observe the real error, and explain which conversion rejected which submitted value and why.
**Checkpoint:** The learner can contrast the successful and failed runs and connect the error to the conversion rule.
**Hint:** Notice which prompt was active and which outer conversion was waiting for the input result.

## Starter Code
```python
# Ask for a quantity and a decimal value.
```

## Completion Criteria
- Explain that input returns text and how int and float convert it
- Trace nested conversion and input calls from inside outward
- Read one whole number with int and one decimal-capable number with float
- Calculate using both converted values and print a labeled result
- Demonstrate and explain valid and invalid numeric input

## Tutor Guidance
Teach Steps 1–3 through type comparisons, call tracing, and predictions before requesting calculator code. Adapt terminology to the learner's age while preserving the difference between text, integers, and decimal-capable numbers. During Steps 4–6, have the learner write and test each addition to the program, and verify real code, Variables, valid output, and one deliberate invalid-input error with read_code and run_code. Treat the error as an experiment and let the learner explain it before summarizing.
