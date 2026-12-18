# Write your first program

## Goals
- Understand how statements, print, variables, assignment, and comments work.
- Store number and text values in variables.
- Print messages and variable values.
- Follow the program from top to bottom.

## Concepts
- Statements
- Comments
- Variables
- Assignment
- print

## Learning Path
### Step 1 — Learn how a program gives instructions
**Explanation:** A program is a sequence of statements that Python follows from top to bottom. `print(...)` is a statement that asks Python to show a value in the Console; the parentheses contain what print should show, and quotation marks tell Python that characters such as `Hello!` are text rather than a variable name.
**Task:** Discuss the example `print("A robot waves!")`: identify the command, the parentheses, the text value, and what the quotation marks change.
**Checkpoint:** The learner can explain why the message needs quotation marks and predict what the example would display.
**Hint:** Compare `"A robot waves!"`, which is text, with an unquoted word, which Python would treat as a name.

### Step 2 — Learn how variables store values
**Explanation:** A variable is a name that lets a program remember a value. In `pet = "fox"`, `pet` is the variable name, `=` stores the value from the right under that name, and the quotation marks make `fox` text; in `jumps = 3`, the unquoted `3` is a number that can be used in calculations.
**Task:** Explain what Python remembers after the two example assignments and why only one value uses quotation marks.
**Checkpoint:** The learner can distinguish the variable names from their values, explain assignment, and identify text versus number values.
**Hint:** Read `=` here as “store the value on the right using the name on the left.”

### Step 3 — Learn execution order and comments
**Explanation:** Python executes one statement at a time from the first line to the last. A line beginning with `#` is a comment for people reading the program, so Python ignores it during execution.
**Task:** Predict the order of the visible messages in `print("First")`, `# A note`, `print("Second")`, and explain what happens to the comment.
**Checkpoint:** The learner predicts both messages in order and explains that the comment produces no Console output.
**Hint:** Trace only executable statements from top to bottom.

### Step 4 — Apply print with your own greeting
**Explanation:** The learner can now apply the print syntax to a new text value of their choice.
**Task:** Write and run one print statement that shows a short greeting.
**Checkpoint:** The Console displays the learner's greeting without an undefined-name or syntax error.
**Hint:** Put the greeting text inside matching quotation marks and then inside print's parentheses.

### Step 5 — Apply variables and labeled output
**Explanation:** Printing a quoted label beside a variable makes output understandable: the label is literal text, while the unquoted variable name retrieves its stored value.
**Task:** Create one text variable for a name and one number variable for an age, then print a clear label and each variable.
**Checkpoint:** Variables shows the correct text and number types, and the Console identifies both stored values.
**Hint:** Separate a quoted label and an unquoted variable name with a comma inside print.

### Step 6 — Complete the ordered program
**Explanation:** Statements, variables, output, and comments can work together in one program whose order is intentional.
**Task:** Add a useful comment and a final printed message at the bottom, then predict and run the complete program.
**Checkpoint:** The greeting, labeled values, and final message appear in the intended order, while the comment does not appear.
**Hint:** Put `#` before the note for the reader and keep the final print as the last executable statement.

## Starter Code
```python
# Write your first program below.
```

## Completion Criteria
- Explain the roles of print, parentheses, quotation marks, variables, assignment, and comments
- Print a greeting
- Assign one text value and one number value to variables
- Print both variable values with clear labels
- Include a comment and a final message in the correct execution order

## Tutor Guidance
Teach Steps 1–3 through short age-appropriate explanations, discussion, and distinct examples before asking for lesson code. Check understanding through predictions and explanations rather than “Do you understand?”. In Steps 4–6, let the learner choose the values and type the solution. Use read_code and run_code to verify the real code, Variables, and Console output, and revisit the relevant concept when an error reveals confusion. Examples may demonstrate syntax but must not provide the completed lesson program.
