# Compare values

## Goals
- Understand Boolean values and comparison questions.
- Distinguish assignment from equality testing.
- Compare numbers and strings with appropriate operators.
- Predict and verify comparison results.

## Concepts
- Booleans
- Equality
- Inequality
- Ordering comparisons

## Learning Path
### Step 1 — Learn Boolean values
**Explanation:** A Boolean is one of exactly two values, `True` or `False`, representing the answer to a yes-or-no question. They are keywords written without quotation marks; `"True"` is instead a string containing four characters.
**Task:** Compare `ready = True` with `word = "True"`, and explain the value and type stored by each assignment.
**Checkpoint:** The learner distinguishes a Boolean from similar-looking text and explains what a Boolean represents.
**Hint:** Quotation marks create text; the unquoted capitalized keywords are Boolean values.

### Step 2 — Learn equality and assignment
**Explanation:** A single `=` stores a value in a variable, while `==` asks whether two values are equal and produces `True` or `False`. The operator `!=` asks the opposite question: whether the values are different.
**Task:** Explain the different jobs in `coins = 5`, `coins == 5`, and `coins != 5`, then predict the two comparison results.
**Checkpoint:** The learner distinguishes storing from testing and correctly predicts equality and inequality.
**Hint:** Read `=` as “store,” `==` as “is equal to?”, and `!=` as “is different from?”.

### Step 3 — Learn ordering and string comparisons
**Explanation:** The operators `<`, `<=`, `>`, and `>=` ask numeric ordering questions when read from left to right. Strings in this lesson are compared for equality, and their exact characters matter, including capitalization.
**Task:** Predict `3 < 7`, `7 <= 7`, and `"Cat" == "cat"`, explaining each answer as a yes-or-no question.
**Checkpoint:** The learner reads ordering operators correctly and explains why capitalization changes string equality.
**Hint:** Say each expression aloud from left to right and compare every character in the strings exactly.

### Step 4 — Apply explicit Booleans and equality
**Explanation:** Storing explicit Boolean values and comparison results makes their types and roles visible in Variables.
**Task:** Create one variable containing True and one containing False, then compare two numbers with `==` and `!=` and store both results.
**Checkpoint:** Variables shows the explicit and calculated Boolean values predicted by the learner.
**Hint:** Write True and False without quotation marks and use a separate result variable for each comparison.

### Step 5 — Apply ordering and string equality
**Explanation:** Testing several focused questions demonstrates that the same Boolean result type can come from different comparison operators and value types.
**Task:** Use at least two ordering operators on numeric variables and compare two text variables for equality, predicting every result first.
**Checkpoint:** The stored results correctly describe the chosen numbers, and the text result changes as expected when capitalization or content changes.
**Hint:** Keep matching types on the two sides of each comparison and read each expression as a question.

### Step 6 — Communicate and verify the comparisons
**Explanation:** Clear labels turn bare True and False output into understandable answers to specific comparison questions.
**Task:** Print every stored comparison result with a descriptive label and run the program to check all predictions.
**Checkpoint:** The Console identifies each comparison and shows the expected Boolean result.
**Hint:** Use one labeled print statement for each comparison so its meaning remains clear.

## Starter Code
```python
# Create values, compare them, and inspect True or False.
```

## Completion Criteria
- Explain Booleans, quoted Boolean-looking text, assignment, equality, and inequality
- Create explicit True and False variables
- Store equality and inequality results
- Use at least two numeric ordering operators
- Compare two strings for equality
- Predict and print clearly labeled Boolean results

## Tutor Guidance
Teach Steps 1–3 with yes-or-no language and contrasting examples before asking for lesson code. Make the distinction between `=`, `==`, and `!=` explicit and adjust terminology to the learner's age. During Steps 4–6, require predictions before execution and verify each real value with read_code, run_code, Variables, and Console output. If a prediction is wrong, trace the expression from left to right rather than giving the replacement answer. Do not introduce if until the next lesson.
