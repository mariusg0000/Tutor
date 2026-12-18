# Make your first decision

## Goals
- Understand how if uses a Boolean condition.
- Understand the colon and four-space indentation that define a block.
- Observe conditional and unconditional execution.
- Build and test one decision with both outcomes.

## Concepts
- if
- Conditions
- Indentation
- Conditional execution

## Learning Path
### Step 1 — Learn how if makes a decision
**Explanation:** An `if` statement evaluates a condition that becomes True or False. When it is True, Python runs the statement's block; when it is False, Python skips that block and continues after it.
**Task:** Discuss a non-code example such as “if it is raining, take an umbrella,” identifying the condition, the action, and what happens when the condition is False.
**Checkpoint:** The learner explains conditional execution as testing first and either running or skipping one action.
**Hint:** Separate the yes-or-no question from the action controlled by its answer.

### Step 2 — Learn the if header and block notation
**Explanation:** In `if temperature < 10:`, `if` begins the decision, the comparison supplies the Boolean condition, and `:` announces that an indented block follows. Exactly four leading spaces place a statement inside that block; indentation is structure, not decoration.
**Task:** Identify every part of the example header and explain why an indented print would run only when the comparison is True.
**Checkpoint:** The learner explains the roles of `if`, the condition, the colon, and four-space indentation.
**Hint:** The colon opens the block, and matching indentation shows which statements belong to it.

### Step 3 — Learn what happens after the block
**Explanation:** The block ends when indentation returns to the same column as the if header. An unindented statement after the block runs regardless of whether the condition was True or False.
**Task:** Predict two runs of an example containing one indented message and one unindented final message: first with a True condition and then with a False condition.
**Checkpoint:** The learner predicts that the block message is conditional while the final message appears in both runs.
**Hint:** Group statements by their starting column before tracing execution.

### Step 4 — Apply a value and condition
**Explanation:** A meaningful numeric value and limit create a condition whose True and False cases can both be tested.
**Task:** Create a numeric variable such as a score, temperature, or age, then write an if header comparing it with a chosen limit.
**Checkpoint:** The variable exists and the program accepts a header containing a valid comparison and final colon.
**Hint:** Put the comparison after if and place the colon at the very end of the header.

### Step 5 — Apply the conditional and final actions
**Explanation:** One four-space-indented message demonstrates the controlled block, while one unindented message demonstrates continued execution.
**Task:** Add an indented print explaining the True result and an unindented completion message after the block.
**Checkpoint:** The two print statements begin in the correct columns and have the intended conditional or unconditional role.
**Hint:** Start the block print with four spaces and align the final print with the if header.

### Step 6 — Verify both outcomes
**Explanation:** Changing only the tested value isolates the condition and demonstrates both paths through the same code structure.
**Task:** Predict and run once with a value that makes the condition True and once with a value that makes it False.
**Checkpoint:** The conditional message appears only in the True run, while the final message appears in both runs as predicted.
**Hint:** Keep the condition and messages unchanged; change only the original numeric value.

## Starter Code
```python
# Choose a value and make one decision about it.
```

## Completion Criteria
- Explain conditions, the if header, colon, indentation, and block boundaries
- Create a numeric value and compare it with a limit
- Place a print statement in a four-space-indented conditional block
- Add one unindented statement after the block
- Predict and demonstrate both True and False runs

## Tutor Guidance
Teach Steps 1–3 through a concrete everyday decision, code-part identification, and execution prediction before practical work. Do not assume that indentation or the colon is self-explanatory. During Steps 4–6, let the learner choose the scenario and type every structural line, then verify syntax and both paths with read_code and run_code. When indentation is wrong, compare starting columns and explain block membership instead of directly replacing the code.
