# Ask the user questions

## Goals
- Understand how input pauses a program and returns text.
- Write clear prompts and save responses in variables.
- Use responses in a personalized message.
- Follow several interactions in execution order.

## Concepts
- input
- Prompts
- User interaction
- String values

## Learning Path
### Step 1 — Learn what input does
**Explanation:** `input(...)` displays its quoted prompt, pauses the program, and waits for the user to submit an answer. The submitted answer becomes a string, and assignment stores that string in a variable, as in `color = input("Choose a color: ")`.
**Task:** Explain the order of events in the example and identify the prompt text, the function call, and the variable that receives the answer.
**Checkpoint:** The learner can describe the pause, submission, string result, and assignment without running lesson code.
**Hint:** Trace the statement from the inner prompt and pause to the returned text and finally the variable on the left of `=`.

### Step 2 — Learn how interaction follows program order
**Explanation:** Two input statements run from top to bottom: the second prompt cannot appear until the first answer is submitted. Clear prompt text tells the user what kind of answer to enter, and a trailing space keeps the typed response visually separate from the prompt.
**Task:** Predict the interaction order for two example questions and explain why both prompts do not appear at once.
**Checkpoint:** The learner predicts the two pauses in order and identifies what makes a prompt clear.
**Hint:** Python must finish the current statement before moving to the next line.

### Step 3 — Learn how stored answers are reused
**Explanation:** Because raw input returns text, its variable can be printed like any other string variable. In `print("You chose", color)`, the quoted label is literal text and the unquoted variable name retrieves the submitted answer.
**Task:** Explain the difference between printing `color` and printing `"color"`, then predict which one shows the user's answer.
**Checkpoint:** The learner distinguishes a variable reference from literal text and explains how the answer reaches the Console.
**Hint:** Without quotation marks Python looks up the stored value; with quotation marks it prints the letters themselves.

### Step 4 — Apply the first interaction
**Explanation:** The first practical input provides a chance to observe the pause and the stored string before adding more moving parts.
**Task:** Ask the user for their name, store the response, run the program, and submit an answer.
**Checkpoint:** The program waits at a clear prompt and Variables shows the submitted name as text.
**Hint:** Assign input with a short quoted prompt to a clearly named variable.

### Step 5 — Apply a second question
**Explanation:** A second input assignment extends the conversation while preserving top-to-bottom execution.
**Task:** Ask for a favorite animal or activity and save the second response in another variable.
**Checkpoint:** The program accepts both responses in order and stores each as text.
**Hint:** Put the second input assignment after the first and use a different variable name.

### Step 6 — Build a friendly response
**Explanation:** Labels, stored responses, and a final message can turn separate questions into a clear, friendly interaction.
**Task:** Print a personalized sentence containing both answers, improve both prompts, and add a final friendly message.
**Checkpoint:** Another person can follow the prompts and understand the personalized response without extra explanation.
**Hint:** Pass quoted text and response variables to print, separated by commas, and inspect the transcript's spacing.

## Starter Code
```python
# Ask two questions and respond to the answers.
```

## Completion Criteria
- Explain input's prompt, pause, string result, assignment, and execution order
- Request and store two text responses
- Use clear prompts for both questions
- Print both submitted values in a personalized response
- End with a friendly message

## Tutor Guidance
Teach Steps 1–3 conversationally before requesting input code. Use a distinct example and make sure the learner can trace the pause, return value, assignment, and variable reference. During practice, add only one interaction at a time and verify the real Console pause, Variables, and transcript with read_code and run_code. Explain that raw input produces text, but defer numeric conversion until the next lesson. Do not invent or silently submit learner answers.
