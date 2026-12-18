// WHAT: Parses and executes Tutor's bounded Python-like educational language.
// HOW: Keeps source locations on a small AST and advances explicit execution frames so input can suspend without blocking.

export const MAX_SOURCE_CHARACTERS = 200_000;
export const MAX_STATEMENTS = 100_000;
export const MAX_OUTPUT_CHARACTERS = 100_000;
export const MAX_STRING_CHARACTERS = 100_000;
export const MAX_NESTING = 64;
const MAX_GRAPHICS_COMMANDS = 10_000;

export type SourceLocation = { line: number; column: number };
export type AssetDescriptor = { id: string; path: string; media_type: string };
type SpriteValue = { kind: "sprite"; id: number; assetId: string; path: string; center_x: number; center_y: number; angle: number; scale: number; alpha: number; visible: boolean; width: null; height: null; removed: boolean };
export type RuntimeValue = number | string | boolean | SpriteValue;
export type RuntimeValueType = "number" | "string" | "boolean" | "sprite";

export type TypedValue = {
  type: RuntimeValueType;
  value: string;
};

export type VariableSnapshot = {
  name: string;
  type: RuntimeValueType;
  value: string;
};

export type VariableChange = {
  name: string;
  previous: TypedValue | null;
  current: TypedValue;
  kind: "created" | "changed";
  property?: string;
};

// WHAT: Carries one validated learner drawing operation across the worker boundary.
// HOW: The discriminant and logical drawing values keep rendering separate from interpreter execution.
export type GraphicsCommand =
  | { type: "clear"; color: string }
  | { type: "line"; x1: number; y1: number; x2: number; y2: number; color: string; width: number }
  | { type: "rectangle"; x: number; y: number; width: number; height: number; color: string; filled: boolean }
  | { type: "circle"; x: number; y: number; radius: number; color: string; filled: boolean }
  | { type: "ellipse"; x: number; y: number; radiusX: number; radiusY: number; color: string; filled: boolean }
  | { type: "sprite-create"; spriteId: number; assetId: string; path: string; center_x: number; center_y: number; angle: number; scale: number; alpha: number; visible: boolean }
  | { type: "sprite-update"; spriteId: number; center_x: number; center_y: number; angle: number; scale: number; alpha: number; visible: boolean }
  | { type: "sprite-remove"; spriteId: number };
export type AudioCommand = { type: "play" | "play-loop"; assetId: string; loop: boolean; volume: number } | { type: "stop-sound" };
export type PointerEvent = { type: "click"; x: number; y: number } | { type: "drag"; spriteId: number; x: number; y: number };

export type InterpreterStep = {
  kind: "step";
  line: number;
  output: string;
      changes: VariableChange[];
      outputTruncated: boolean;
      graphics?: GraphicsCommand;
      audio?: AudioCommand;
} | {
  kind: "sleeping";
  line: number;
  seconds: number;
  snapshot: VariableSnapshot[];
  changes: VariableChange[];
  outputTruncated: boolean;
} | {
  kind: "waiting-input";
  line: number;
  prompt: string;
  snapshot: VariableSnapshot[];
  changes: VariableChange[];
  outputTruncated: boolean;
} | {
  kind: "event-idle";
  snapshot: VariableSnapshot[];
  changes: VariableChange[];
  outputTruncated: boolean;
} | {
  kind: "terminal";
  status: "completed" | "syntax-error" | "runtime-error" | "limit-error";
  error?: string;
  line?: number;
  diagnostic?: InterpreterDiagnostic;
  snapshot: VariableSnapshot[];
  changes: VariableChange[];
  outputTruncated: boolean;
};

type TokenKind = "identifier" | "number" | "string" | "operator" | "punctuation" | "eof";
type Token = { kind: TokenKind; text: string; location: SourceLocation; endColumn: number };

type Expr =
  | { kind: "literal"; value: RuntimeValue; location: SourceLocation }
  | { kind: "variable"; name: string; location: SourceLocation }
  | { kind: "unary"; operator: string; operand: Expr; location: SourceLocation }
  | { kind: "binary"; operator: string; left: Expr; right: Expr; location: SourceLocation }
  | { kind: "call"; name: string; args: Expr[]; location: SourceLocation }
  | { kind: "member"; object: Expr; name: string; location: SourceLocation };

type InputExpression = { wrapper: "input" | "int" | "float" | "str"; prompt: Expr | null };
type StatementBase = { location: SourceLocation };
type Statement =
  | (StatementBase & { kind: "assignment"; name: string; property?: string; value: Expr; input: InputExpression | null })
  | (StatementBase & { kind: "print"; values: Expr[] })
  | (StatementBase & { kind: "graphics"; name: GraphicsStatementName; args: Expr[]; sourceText: string })
  | (StatementBase & { kind: "sleep"; value: Expr })
  | (StatementBase & { kind: "audio"; name: "play" | "play_loop" | "stop_sound"; args: Expr[] })
  | (StatementBase & { kind: "remove-sprite"; object: Expr })
  | (StatementBase & { kind: "if"; clauses: { condition: Expr; body: Block; location: SourceLocation }[]; elseBody: Block | null })
  | (StatementBase & { kind: "for"; name: string; iterable: Expr; body: Block })
  | (StatementBase & { kind: "while"; condition: Expr; body: Block });
type EventHandlers = { click: Block | null; drag: Map<string, Block> };
type Program = { statements: Block; handlers: EventHandlers };
type Block = Statement[];
type GraphicsStatementName = "clear" | "line" | "rectangle" | "circle" | "ellipse";

// WHAT: One code per distinct learner-facing diagnostic text, kept separate from the English wording.
// HOW: snake_case identifiers double as keys into INTERPRETER_MESSAGES_EN and into each locale's interpreterMessages block.
export type InterpreterErrorCode =
  | "malformed_number"
  | "number_not_finite"
  | "malformed_string"
  | "unterminated_string"
  | "nesting_limit"
  | "unexpected_closing_parenthesis"
  | "unsupported_character"
  | "source_too_large"
  | "tabs_not_allowed"
  | "indentation_four_spaces"
  | "unexpected_token_in_expression"
  | "expected_comma_or_paren"
  | "invalid_member_access"
  | "expected_closing_parenthesis"
  | "expected_expression"
  | "input_only_in_assignment"
  | "range_only_in_for"
  | "unsupported_function_call"
  | "graphics_missing_parenthesis"
  | "graphics_empty_argument"
  | "graphics_invalid_argument_count"
  | "expected_statement"
  | "print_requires_parentheses"
  | "print_empty_argument"
  | "misplaced_control_header"
  | "unsupported_standalone_call"
  | "only_simple_assignment"
  | "unsupported_keyword"
  | "augmented_assignment"
  | "expected_indented_block"
  | "inconsistent_indentation"
  | "unexpected_branch"
  | "if_requires_condition"
  | "malformed_else"
  | "malformed_elif"
  | "elif_requires_condition"
  | "malformed_for"
  | "for_requires_range"
  | "while_requires_condition_colon"
  | "while_requires_condition"
  | "program_must_start_at_zero"
  | "unexpected_indentation"
  | "sleep_negative"
  | "sleep_too_long"
  | "sprite_removed"
  | "graphics_dimension_positive"
  | "line_width_too_large"
  | "color_string_required"
  | "unsupported_color"
  | "graphics_command_limit"
  | "only_range_in_for"
  | "range_arguments_integer"
  | "range_step_zero"
  | "variable_not_defined"
  | "sprite_width_unavailable"
  | "sprite_height_unavailable"
  | "unsupported_sprite_member"
  | "sprite_requires_one_argument"
  | "sprite_path_must_be_string"
  | "sprite_path_empty"
  | "sprite_asset_missing"
  | "key_pressed_requires_one_argument"
  | "key_name_must_be_string"
  | "unsupported_key_name"
  | "unsupported_call"
  | "incompatible_types"
  | "boolean_only_equality"
  | "plus_requires_matching_types"
  | "division_by_zero"
  | "sprite_value_required"
  | "sprite_property_read_only"
  | "sprite_scale_positive"
  | "sprite_alpha_range"
  | "invalid_conversion"
  | "boolean_required"
  | "number_required"
  | "result_not_finite"
  | "string_limit"
  | "statement_limit"
  | "no_input_pending"
  | "execution_failed";

// WHAT: Kid-friendly English wording for every diagnostic code, used to build InterpreterError.message.
// HOW: `{placeholder}` markers are substituted the same way createTranslator does for localized text.
export const INTERPRETER_MESSAGES_EN: Record<InterpreterErrorCode, string> = {
  malformed_number: "That doesn't look like a valid number. Check the digits and try again, like 3 or 3.14.",
  number_not_finite: "That number is too big for the computer to store. Use a smaller number.",
  malformed_string: "I don't understand that backslash code in your text. Use \\n, \\t, \\\\, \\', or \\\" instead.",
  unterminated_string: "This text is missing its closing quote. Add \" or ' at the end.",
  nesting_limit: "You've nested parentheses or blocks too deeply. Simplify your code so it isn't nested so many levels deep.",
  unexpected_closing_parenthesis: "There's an extra ')' here with no matching '('. Remove it or add the missing '('.",
  unsupported_character: "I don't understand the symbol '{char}'. Lists like [1, 2, 3] and { } groups aren't available in this language yet, and some symbols can't be used at all.",
  source_too_large: "Your program is too long for the computer to run. Try making it shorter.",
  tabs_not_allowed: "Don't use the Tab key to indent. Use exactly 4 spaces instead.",
  indentation_four_spaces: "Use exactly 4 spaces to indent this line.",
  unexpected_token_in_expression: "There's something extra on this line that doesn't belong. Check for typos or missing operators like + or =.",
  expected_comma_or_paren: "I expected a comma ',' or a closing ')' here. Check your parentheses.",
  invalid_member_access: "After the dot '.', I expected a property name like center_x. Check what comes after the dot.",
  expected_closing_parenthesis: "This is missing a closing ')'. Add one where it belongs.",
  expected_expression: "I expected a value here, like a number, some text, or a variable name. Something is missing.",
  input_only_in_assignment: "input() can only be used to give a variable a value, like name = input(\"...\"). It can't be used anywhere else.",
  range_only_in_for: "range() can only be used in a for loop, like for i in range(10):.",
  unsupported_function_call: "That function call isn't available in this language yet. Check the function name.",
  graphics_missing_parenthesis: "This drawing command is missing its closing ')'. Add one at the end.",
  graphics_empty_argument: "One of the values inside the parentheses is missing. Fill in every value, separated by commas.",
  graphics_invalid_argument_count: "{name}() doesn't have the right number of values inside the parentheses. Check how many values it needs.",
  expected_statement: "This line is empty or incomplete. Write a full instruction here.",
  print_requires_parentheses: "print needs parentheses around what you want to show, like print(\"hello\").",
  print_empty_argument: "One of the values inside print(...) is missing. Fill in every value, separated by commas.",
  misplaced_control_header: "if, for, while, and else must start their own line and control an indented block beneath them.",
  unsupported_standalone_call: "You can't call a function by itself on this line. Use print(...), or store the result in a variable.",
  only_simple_assignment: "This line should set one variable to one value, like x = 5. Check the = sign and what's around it.",
  unsupported_keyword: "'{word}' is not available in this language yet.",
  augmented_assignment: "Write {name} = {name} {op} ... instead of {op}=.",
  expected_indented_block: "This needs an indented block of code beneath it. Add a line indented by 4 spaces after the colon.",
  inconsistent_indentation: "The spacing at the start of this line doesn't match the lines around it. Use 4 spaces per indent level, consistently.",
  unexpected_branch: "elif or else must come right after an if block, with the same indentation. Check what comes before this line.",
  if_requires_condition: "Write if followed by a condition and a colon, like if x > 0:.",
  malformed_else: "Write else on its own, followed only by a colon, like else:.",
  malformed_elif: "Write elif followed by a condition and a colon, like elif x > 0:.",
  elif_requires_condition: "elif needs a condition before the colon, like elif x > 0:.",
  malformed_for: "Write for followed by a variable name, in, a range, and a colon, like for i in range(10):.",
  for_requires_range: "for can only loop over range(...), with one, two, or three numbers inside, like for i in range(10):.",
  while_requires_condition_colon: "Write while followed by a condition and a colon, like while x < 10:.",
  while_requires_condition: "while needs a condition before the colon, like while x < 10:.",
  program_must_start_at_zero: "The very first line of your program can't be indented. Remove the spaces before it.",
  unexpected_indentation: "This line is indented but nothing before it expects an indented block. Remove the extra spaces.",
  sleep_negative: "sleep() needs a number of seconds that isn't negative. Use 0 or a positive number.",
  sleep_too_long: "sleep() can wait for at most 60 seconds. Use a smaller number.",
  sprite_removed: "This Sprite was already removed with .remove(), so you can't use it anymore.",
  graphics_dimension_positive: "Sizes for drawing must be greater than 0. Use a positive number for width, height, or radius.",
  line_width_too_large: "The line width can be at most 100. Use a smaller number.",
  color_string_required: "This needs a color written as text, like \"red\" or \"#ff0000\".",
  unsupported_color: "I don't recognize that color. Use a color name like \"red\" or a code like \"#ff0000\".",
  graphics_command_limit: "Your program has drawn too many shapes. Draw fewer shapes, for example by clearing the screen more often.",
  only_range_in_for: "for can only loop over range(...). Use something like for i in range(10):.",
  range_arguments_integer: "range() only works with whole numbers, not decimals. Remove the decimal point.",
  range_step_zero: "The step in range(...) can't be 0, or the loop would never move. Use a number other than 0.",
  variable_not_defined: "I don't know '{name}' yet. Give it a value first, like {name} = 0.",
  sprite_width_unavailable: "A Sprite's width isn't available while your program is running. Remove .width from this line.",
  sprite_height_unavailable: "A Sprite's height isn't available while your program is running. Remove .height from this line.",
  unsupported_sprite_member: "Sprites don't have that property. Use center_x, center_y, angle, scale, alpha, or visible.",
  sprite_requires_one_argument: "Sprite(...) needs exactly one value inside the parentheses: the picture's path.",
  sprite_path_must_be_string: "The Sprite's path must be text, like \"cat.png\".",
  sprite_path_empty: "The Sprite's path can't be empty. Give it the name of a picture, like \"cat.png\".",
  sprite_asset_missing: "I can't find that picture, or it isn't a supported type. Check the file name and upload it in My Assets.",
  key_pressed_requires_one_argument: "key_pressed(...) needs exactly one value inside the parentheses: the key's name.",
  key_name_must_be_string: "The key name must be text, like \"left\" or \"space\".",
  unsupported_key_name: "I don't recognize that key name. Try \"left\", \"right\", \"up\", \"down\", \"space\", \"enter\", \"escape\", or a single letter or digit.",
  unsupported_call: "{name}() can't be used here. Check where this function is allowed.",
  incompatible_types: "You're comparing two different kinds of values, like a number and some text. Compare values of the same kind.",
  boolean_only_equality: "True and False can only be compared with == or !=, not with < or >.",
  plus_requires_matching_types: "+ needs two numbers or two pieces of text, not a mix. Check both sides of the +.",
  division_by_zero: "You can't divide by 0. Check the value on the right side of /, //, or %.",
  sprite_value_required: "This needs a Sprite here, like one created with Sprite(\"cat.png\").",
  sprite_property_read_only: "You can't change a Sprite's {property}. Only center_x, center_y, angle, scale, alpha, and visible can be changed.",
  sprite_scale_positive: "A Sprite's scale must be greater than 0. Use a positive number.",
  sprite_alpha_range: "A Sprite's alpha must be a whole number from 0 to 255.",
  invalid_conversion: "That answer can't be turned into {wrapper}. Type a value that fits, like a whole number for int or a number for float.",
  boolean_required: "This needs to be True or False here. Check your condition.",
  number_required: "This needs to be a number here. Check the value you used.",
  result_not_finite: "That calculation produced a number too big to use. Try smaller numbers.",
  string_limit: "This text got too long for the computer to handle. Use shorter text.",
  statement_limit: "Your program ran too many steps. Check for a loop that never ends.",
  no_input_pending: "There's no question waiting for an answer right now.",
  execution_failed: "Something unexpected went wrong while running your program. Try again.",
};

export type InterpreterDiagnostic = {
  category: "syntax" | "runtime" | "limit";
  code: InterpreterErrorCode;
  params: Record<string, string>;
  line: number;
  column: number;
};

function substituteParams(text: string, params: Record<string, string>): string {
  return text.replace(/\{(\w+)\}/g, (match, name: string) => (Object.prototype.hasOwnProperty.call(params, name) ? params[name] : match));
}

export class InterpreterError extends Error {
  readonly line: number;
  readonly column: number;
  readonly category: "syntax" | "runtime" | "limit";
  readonly code: InterpreterErrorCode;
  readonly params: Record<string, string>;

  constructor(category: "syntax" | "runtime" | "limit", location: SourceLocation, code: InterpreterErrorCode, params: Record<string, string> = {}) {
    super(`Line ${location.line}, column ${location.column}: ${substituteParams(INTERPRETER_MESSAGES_EN[code], params)}`);
    this.name = "InterpreterError";
    this.line = location.line;
    this.column = location.column;
    this.category = category;
    this.code = code;
    this.params = params;
  }
}

function syntax(location: SourceLocation, code: InterpreterErrorCode, params?: Record<string, string>): never {
  throw new InterpreterError("syntax", location, code, params);
}

function runtime(location: SourceLocation, code: InterpreterErrorCode, params?: Record<string, string>): never {
  throw new InterpreterError("runtime", location, code, params);
}

function limit(location: SourceLocation, code: InterpreterErrorCode, params?: Record<string, string>): never {
  throw new InterpreterError("limit", location, code, params);
}

function normalizeSource(source: string): string {
  return source.replace(/\r\n?/g, "\n");
}

function tokenizeLine(text: string, line: number, columnOffset: number): Token[] {
  const tokens: Token[] = [];
  let index = 0;
  let parentheses = 0;
  const location = (at: number): SourceLocation => ({ line, column: columnOffset + at });
  const makeToken = (kind: TokenKind, value: string, start: number, end: number): Token => ({
    kind,
    text: value,
    location: location(start),
    endColumn: columnOffset + end,
  });
  while (index < text.length) {
    const character = text[index];
    if (character === " " || character === "\t") {
      index += 1;
      continue;
    }
    if (character === "#") {
      break;
    }
    if (/[A-Za-z_]/.test(character)) {
      const start = index;
      index += 1;
      while (index < text.length && /[A-Za-z0-9_]/.test(text[index])) {
        index += 1;
      }
      tokens.push(makeToken("identifier", text.slice(start, index), start, index));
      continue;
    }
    if (/[0-9]/.test(character) || (character === "." && /[0-9]/.test(text[index + 1] ?? ""))) {
      const start = index;
      const match = text.slice(index).match(/^(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?/);
      if (match === null) {
        syntax(location(index), "malformed_number");
      }
      index += match[0].length;
      if (/[A-Za-z_.]/.test(text[index] ?? "")) {
        syntax(location(start), "malformed_number");
      }
      const value = Number(match[0]);
      if (!Number.isFinite(value)) {
        syntax(location(start), "number_not_finite");
      }
      tokens.push(makeToken("number", match[0], start, index));
      continue;
    }
    if (character === "'" || character === '"') {
      const start = index;
      const quote = character;
      index += 1;
      let value = "";
      let closed = false;
      while (index < text.length) {
        const current = text[index];
        if (current === quote) {
          index += 1;
          closed = true;
          break;
        }
        if (current === "\n" || current === "\r") {
          break;
        }
        if (current === "\\") {
          index += 1;
          const escaped = text[index];
          const escapes: Record<string, string> = { n: "\n", r: "\r", t: "\t", "\\": "\\", "'": "'", '"': '"' };
          if (escaped === undefined || escapes[escaped] === undefined) {
            syntax(location(index - 1), "malformed_string");
          }
          value += escapes[escaped];
          index += 1;
        } else {
          value += current;
          index += 1;
        }
      }
      if (!closed) {
        syntax(location(start), "unterminated_string");
      }
      tokens.push(makeToken("string", value, start, index));
      continue;
    }
    const two = text.slice(index, index + 2);
    if (["==", "!=", "<=", ">=", "//"].includes(two)) {
      tokens.push(makeToken("operator", two, index, index + 2));
      index += 2;
      continue;
    }
    if ("+-*/%<>=():,.".includes(character)) {
      if (character === "(") {
        parentheses += 1;
        if (parentheses > MAX_NESTING) limit(location(index), "nesting_limit");
      } else if (character === ")") {
        parentheses -= 1;
        if (parentheses < 0) syntax(location(index), "unexpected_closing_parenthesis");
      }
      const kind: TokenKind = "() :,.".includes(character) ? "punctuation" : "operator";
      tokens.push(makeToken(kind, character, index, index + 1));
      index += 1;
      continue;
    }
    syntax(location(index), "unsupported_character", { char: character });
  }
  return tokens;
}

type ParsedLine = { indent: number; tokens: Token[]; line: number; sourceText: string };

function tokenizeSource(source: string): ParsedLine[] {
  const normalized = normalizeSource(source);
  if (normalized.length > MAX_SOURCE_CHARACTERS) {
    limit({ line: 1, column: 1 }, "source_too_large");
  }
  const result: ParsedLine[] = [];
  const lines = normalized.split("\n");
  lines.forEach((text, index) => {
    if (text.includes("\t")) {
      syntax({ line: index + 1, column: text.indexOf("\t") + 1 }, "tabs_not_allowed");
    }
    let spaces = 0;
    while (spaces < text.length && text[spaces] === " ") {
      spaces += 1;
    }
    if (spaces % 4 !== 0) {
      syntax({ line: index + 1, column: 1 }, "indentation_four_spaces");
    }
    const tokens = tokenizeLine(text.slice(spaces), index + 1, spaces + 1);
    if (tokens.length > 0) {
      if (spaces / 4 > MAX_NESTING) {
        limit(tokens[0].location, "nesting_limit");
      }
       result.push({
         indent: spaces / 4,
         tokens,
         line: index + 1,
         sourceText: text.slice(tokens[0].location.column - 1, tokens[tokens.length - 1].endColumn - 1),
       });
    }
  });
  return result;
}

class ExpressionParser {
  private index = 0;

  constructor(private readonly tokens: Token[], private readonly eofLocation: SourceLocation) {}

  parse(): Expr {
    const value = this.parseBinary(0);
    if (!this.atEnd()) {
      syntax(this.current().location, "unexpected_token_in_expression");
    }
    return value;
  }

  private current(): Token {
    return this.tokens[this.index] ?? { kind: "eof", text: "", location: this.eofLocation, endColumn: this.eofLocation.column };
  }

  private atEnd(): boolean {
    return this.index >= this.tokens.length;
  }

  private take(text?: string): Token | null {
    const token = this.current();
    if (token.kind === "eof" || (text !== undefined && token.text !== text)) {
      return null;
    }
    this.index += 1;
    return token;
  }

  private parseBinary(minimum: number): Expr {
    const precedence: Record<string, number> = { or: 1, and: 2, "==": 3, "!=": 3, "<": 3, "<=": 3, ">": 3, ">=": 3, "+": 4, "-": 4, "*": 5, "/": 5, "//": 5, "%": 5 };
    let left = this.parseUnary();
    while (true) {
      const operator = this.current().text;
      const level = precedence[operator];
      if (level === undefined || level < minimum) {
        break;
      }
      const token = this.current();
      this.index += 1;
      const right = this.parseBinary(level + 1);
      left = { kind: "binary", operator, left, right, location: token.location };
    }
    return left;
  }

  private parseUnary(): Expr {
    const token = this.current();
    if (token.text === "not" || token.text === "+" || token.text === "-") {
      this.index += 1;
      return { kind: "unary", operator: token.text, operand: this.parseUnary(), location: token.location };
    }
    return this.parsePrimary();
  }

  private parsePrimary(): Expr {
    const token = this.current();
    if (token.kind === "number") {
      this.index += 1;
      return { kind: "literal", value: Number(token.text), location: token.location };
    }
    if (token.kind === "string") {
      this.index += 1;
      return { kind: "literal", value: token.text, location: token.location };
    }
    if (token.kind === "identifier") {
      this.index += 1;
      if (token.text === "True" || token.text === "False") {
        return { kind: "literal", value: token.text === "True", location: token.location };
      }
      if (this.take("(") !== null) {
        const args: Expr[] = [];
        if (this.take(")") === null) {
          while (true) {
            args.push(this.parseBinary(0));
            if (this.take(")") !== null) {
              break;
            }
            if (this.take(",") === null) {
              syntax(this.current().location, "expected_comma_or_paren");
            }
          }
        }
        let result: Expr = { kind: "call", name: token.text, args, location: token.location };
        while (this.take(".") !== null) {
          const member = this.current();
          if (member.kind !== "identifier") syntax(member.location, "invalid_member_access");
          this.index += 1;
          result = { kind: "member", object: result, name: member.text, location: member.location };
        }
        return result;
      }
      let result: Expr = { kind: "variable", name: token.text, location: token.location };
      while (this.take(".") !== null) {
        const member = this.current();
        if (member.kind !== "identifier") syntax(member.location, "invalid_member_access");
        this.index += 1;
        result = { kind: "member", object: result, name: member.text, location: member.location };
      }
      return result;
    }
    if (this.take("(") !== null) {
      const expression = this.parseBinary(0);
      if (this.take(")") === null) {
        syntax(this.current().location, "expected_closing_parenthesis");
      }
      return expression;
    }
    syntax(token.location, "expected_expression");
  }
}

function expression(tokens: Token[], location: SourceLocation, eofLocation?: SourceLocation): Expr {
  const end = eofLocation ?? (tokens.length === 0
    ? location
    : { line: tokens[tokens.length - 1].location.line, column: tokens[tokens.length - 1].endColumn });
  if (tokens.length === 0) {
    syntax(end, "expected_expression");
  }
  return new ExpressionParser(tokens, end).parse();
}

function isToken(tokens: Token[], index: number, text: string): boolean {
  return tokens[index]?.text === text;
}

function splitAt(tokens: Token[], text: string): number {
  let depth = 0;
  for (let index = 0; index < tokens.length; index += 1) {
    if (tokens[index].text === "(") depth += 1;
    if (tokens[index].text === ")") depth -= 1;
    if (depth === 0 && tokens[index].text === text) return index;
  }
  return -1;
}

function parseInputExpression(value: Expr, location: SourceLocation): InputExpression | null {
  if (value.kind === "call" && value.name === "input" && value.args.length <= 1) {
    return { wrapper: "input", prompt: value.args[0] === undefined ? null : rejectCalls(value.args[0], location) };
  }
  if (value.kind === "call" && (value.name === "int" || value.name === "float" || value.name === "str") && value.args.length === 1) {
    const argument = value.args[0];
    if (argument.kind === "call" && argument.name === "input" && argument.args.length <= 1) {
      return { wrapper: value.name, prompt: argument.args[0] === undefined ? null : rejectCalls(argument.args[0], location) };
    }
  }
  if (containsCall(value, "input")) syntax(location, "input_only_in_assignment");
  if (containsCall(value, "range")) syntax(location, "range_only_in_for");
  validateAssignmentCalls(value, location);
  return null;
}

function validateAssignmentCalls(value: Expr, location: SourceLocation): void {
  if (value.kind === "call") {
    if (value.name !== "Sprite" && value.name !== "key_pressed") syntax(location, "unsupported_function_call");
    if (value.args.some((argument) => containsAnyCall(argument))) syntax(location, "unsupported_function_call");
    return;
  }
  if (value.kind === "unary") validateAssignmentCalls(value.operand, location);
  else if (value.kind === "binary") {
    validateAssignmentCalls(value.left, location);
    validateAssignmentCalls(value.right, location);
  } else if (value.kind === "member" && containsAnyCall(value.object)) {
    syntax(location, "unsupported_function_call");
  }
}

function containsCall(value: Expr, name: string): boolean {
  if (value.kind === "call") return value.name === name || value.args.some((item) => containsCall(item, name));
  if (value.kind === "unary") return containsCall(value.operand, name);
  if (value.kind === "binary") return containsCall(value.left, name) || containsCall(value.right, name);
  if (value.kind === "member") return containsCall(value.object, name);
  return false;
}

function containsAnyCall(value: Expr): boolean {
  if (value.kind === "call") return true;
  if (value.kind === "unary") return containsAnyCall(value.operand);
  if (value.kind === "binary") return containsAnyCall(value.left) || containsAnyCall(value.right);
  if (value.kind === "member") return containsAnyCall(value.object);
  return false;
}

function rejectCalls(value: Expr, location: SourceLocation): Expr {
  if (containsAnyCall(value)) syntax(location, "unsupported_function_call");
  return value;
}

function isGraphicsStatementName(value: string): value is GraphicsStatementName {
  return ["clear", "line", "rectangle", "circle", "ellipse"].includes(value);
}

function graphicsArity(name: GraphicsStatementName): { minimum: number; maximum: number } {
  if (name === "clear") return { minimum: 0, maximum: 1 };
  if (name === "line") return { minimum: 4, maximum: 6 };
  if (name === "circle") return { minimum: 3, maximum: 5 };
  return { minimum: 4, maximum: 6 };
}

function parseGraphicsStatement(tokens: Token[], location: SourceLocation, sourceText: string): Statement | null {
  const first = tokens[0];
  if (first === undefined || first.kind !== "identifier" || !isGraphicsStatementName(first.text) || tokens[1]?.text !== "(") return null;
  const name = first.text;
  if (tokens[tokens.length - 1]?.text !== ")") syntax(first.location, "graphics_missing_parenthesis");
  const inner = tokens.slice(2, -1);
  const args: Expr[] = [];
  if (inner.length > 0) {
    let start = 0;
    let depth = 0;
    for (let index = 0; index <= inner.length; index += 1) {
      const token = inner[index];
      if (token?.text === "(") depth += 1;
      if (token?.text === ")") depth -= 1;
      if (index === inner.length || (depth === 0 && token?.text === ",")) {
        if (index === start) syntax(first.location, "graphics_empty_argument");
        args.push(rejectCalls(expression(inner.slice(start, index), inner[start].location), first.location));
        start = index + 1;
      }
    }
  }
  const arity = graphicsArity(name);
  if (args.length < arity.minimum || args.length > arity.maximum) {
    syntax(first.location, "graphics_invalid_argument_count", { name });
  }
  return { kind: "graphics", name, args, location: location, sourceText };
}

// WHAT: Keywords the language reserves but does not implement, surfaced with a dedicated diagnostic instead of a generic parse failure.
const UNSUPPORTED_KEYWORDS = new Set([
  "def", "class", "import", "from", "try", "except", "finally", "return", "break", "continue",
  "lambda", "global", "nonlocal", "with", "pass", "yield", "del", "assert", "raise",
]);

const AUGMENTED_ASSIGNMENT_OPERATORS = ["+", "-", "*", "/", "//", "%"];

function parseStatement(tokens: Token[], location: SourceLocation, sourceText: string): Statement {
  if (tokens.length === 0) syntax(location, "expected_statement");
  if (tokens[0].kind === "identifier" && UNSUPPORTED_KEYWORDS.has(tokens[0].text)) {
    syntax(tokens[0].location, "unsupported_keyword", { word: tokens[0].text });
  }
  const graphics = parseGraphicsStatement(tokens, location, sourceText);
  if (graphics !== null) return graphics;
  if (tokens[0]?.text === "sleep" && tokens[1]?.text === "(" && tokens[tokens.length - 1]?.text === ")") {
    return { kind: "sleep", value: expression(tokens.slice(2, -1), tokens[0].location), location: tokens[0].location };
  }
  if (tokens[0]?.kind === "identifier" && ["play", "play_loop", "stop_sound"].includes(tokens[0].text) && tokens[1]?.text === "(" && tokens[tokens.length - 1]?.text === ")") {
    const name = tokens[0].text as "play" | "play_loop" | "stop_sound";
    const args: Expr[] = [];
    const inner = tokens.slice(2, -1);
    if (inner.length > 0) {
      let start = 0;
      let depth = 0;
      for (let index = 0; index <= inner.length; index += 1) {
        const token = inner[index];
        if (token?.text === "(") depth += 1;
        if (token?.text === ")") depth -= 1;
        if (index === inner.length || (depth === 0 && token?.text === ",")) {
          if (index === start) syntax(tokens[0].location, "graphics_empty_argument");
          args.push(expression(inner.slice(start, index), inner[start].location));
          start = index + 1;
        }
      }
    }
    const valid = name === "stop_sound" ? args.length === 0 : args.length >= 1 && args.length <= 2;
    if (!valid) syntax(tokens[0].location, "graphics_invalid_argument_count", { name });
    return { kind: "audio", name, args, location: tokens[0].location };
  }
  if (tokens.length === 5 && tokens[0].kind === "identifier" && tokens[1].text === "." && tokens[2].text === "remove" && tokens[3].text === "(" && tokens[4].text === ")") {
    return { kind: "remove-sprite", object: { kind: "variable", name: tokens[0].text, location: tokens[0].location }, location: tokens[0].location };
  }
  if (tokens[0].text === "print") {
    if (!isToken(tokens, 1, "(") || tokens[tokens.length - 1]?.text !== ")") {
      syntax(tokens[0].location, "print_requires_parentheses");
    }
    const inner = tokens.slice(2, -1);
    const values: Expr[] = [];
    if (inner.length > 0) {
      let start = 0;
      let depth = 0;
      for (let index = 0; index <= inner.length; index += 1) {
        const token = inner[index];
        if (token?.text === "(") depth += 1;
        if (token?.text === ")") depth -= 1;
        if (index === inner.length || (depth === 0 && token.text === ",")) {
          if (index === start) syntax(tokens[0].location, "print_empty_argument");
          values.push(rejectCalls(expression(inner.slice(start, index), inner[start].location), tokens[0].location));
          start = index + 1;
        }
      }
    }
    return { kind: "print", values, location: tokens[0].location };
  }
  if (["if", "elif", "else", "for", "while"].includes(tokens[0].text)) {
    syntax(tokens[0].location, "misplaced_control_header");
  }
  if (tokens[0].kind === "identifier" && tokens[1]?.text === "(") {
    syntax(tokens[0].location, "unsupported_standalone_call");
  }
  if (tokens[0].kind === "identifier" && AUGMENTED_ASSIGNMENT_OPERATORS.includes(tokens[1]?.text ?? "") && tokens[2]?.text === "=") {
    syntax(tokens[0].location, "augmented_assignment", { name: tokens[0].text, op: tokens[1].text });
  }
  const equals = splitAt(tokens, "=");
  if (equals < 1 || tokens[0].kind !== "identifier" || (equals !== 1 && (equals !== 3 || tokens[1].text !== "." || tokens[2].kind !== "identifier"))) {
    syntax(tokens[0].location, "only_simple_assignment");
  }
  const rhsStart = equals === 3 ? 4 : 2;
  const valueTokens = tokens.slice(rhsStart);
  const equalsToken = tokens[equals];
  const value = expression(valueTokens, valueTokens[0]?.location ?? location, {
    line: equalsToken.location.line,
    column: equalsToken.endColumn,
  });
  return { kind: "assignment", name: tokens[0].text, ...(equals === 3 ? { property: tokens[2].text } : {}), value, input: parseInputExpression(value, location), location: tokens[0].location };
}

function requireBody(lines: ParsedLine[], headerIndex: number, indent: number): { block: Block; index: number } {
  const body = parseBlock(lines, headerIndex + 1, indent + 1);
  if (body.index === headerIndex + 1) {
    syntax(lines[headerIndex].tokens[0].location, "expected_indented_block");
  }
  return body;
}

function parseBlock(lines: ParsedLine[], index: number, indent: number): { block: Block; index: number } {
  const block: Block = [];
  while (index < lines.length) {
    const line = lines[index];
    if (line.indent < indent) break;
    if (line.indent > indent) syntax(line.tokens[0].location, "inconsistent_indentation");
    const tokens = line.tokens;
    if (["elif", "else"].includes(tokens[0].text)) syntax(tokens[0].location, "unexpected_branch");
    if (tokens[0].text === "if") {
      const conditionTokens = tokens[tokens.length - 1].text === ":" ? tokens.slice(1, -1) : [];
      if (conditionTokens.length === 0) syntax(tokens[0].location, "if_requires_condition");
      const first = requireBody(lines, index, indent);
      const clauses = [{ condition: rejectCalls(expression(conditionTokens, conditionTokens[0].location), tokens[0].location), body: first.block, location: tokens[0].location }];
      index = first.index;
      let elseBody: Block | null = null;
      while (index < lines.length && lines[index].indent === indent && (lines[index].tokens[0].text === "elif" || lines[index].tokens[0].text === "else")) {
        const branch = lines[index];
        if (branch.tokens[0].text === "else") {
          if (elseBody !== null || branch.tokens[branch.tokens.length - 1].text !== ":" || branch.tokens.length !== 2) {
            syntax(branch.tokens[0].location, "malformed_else");
          }
           const parsed = requireBody(lines, index, indent);
          elseBody = parsed.block;
          index = parsed.index;
          break;
        }
        if (elseBody !== null || branch.tokens[branch.tokens.length - 1].text !== ":") syntax(branch.tokens[0].location, "malformed_elif");
         const parsed = requireBody(lines, index, indent);
         const condition = branch.tokens.slice(1, -1);
         if (condition.length === 0) syntax(branch.tokens[0].location, "elif_requires_condition");
         clauses.push({ condition: rejectCalls(expression(condition, condition[0].location), branch.tokens[0].location), body: parsed.block, location: branch.tokens[0].location });
        index = parsed.index;
      }
      block.push({ kind: "if", clauses, elseBody, location: tokens[0].location });
      continue;
    }
    if (tokens[0].text === "for") {
      if (tokens[tokens.length - 1]?.text !== ":" || tokens.length < 6 || tokens[1].kind !== "identifier" || tokens[2].text !== "in") {
        syntax(tokens[0].location, "malformed_for");
      }
       const body = requireBody(lines, index, indent);
      const rangeTokens = tokens.slice(3, -1);
      const iterable = expression(rangeTokens, rangeTokens[0]?.location ?? tokens[0].location);
       if (iterable.kind !== "call" || iterable.name !== "range" || iterable.args.length < 1 || iterable.args.length > 3) {
         syntax(tokens[0].location, "for_requires_range");
       }
       if (iterable.args.some((argument) => containsAnyCall(argument))) {
         syntax(tokens[0].location, "unsupported_function_call");
       }
      block.push({ kind: "for", name: tokens[1].text, iterable, body: body.block, location: tokens[0].location });
      index = body.index;
      continue;
    }
    if (tokens[0].text === "while") {
      if (tokens[tokens.length - 1]?.text !== ":") syntax(tokens[0].location, "while_requires_condition_colon");
      const condition = tokens.slice(1, -1);
      if (condition.length === 0) syntax(tokens[0].location, "while_requires_condition");
       const body = requireBody(lines, index, indent);
       block.push({ kind: "while", condition: rejectCalls(expression(condition, condition[0].location), tokens[0].location), body: body.block, location: tokens[0].location });
      index = body.index;
      continue;
    }
     block.push(parseStatement(tokens, tokens[0].location, line.sourceText));
    index += 1;
  }
  if (index < lines.length && lines[index].indent > indent) syntax(lines[index].tokens[0].location, "inconsistent_indentation");
  return { block, index };
}

export function parseSource(source: string): Block {
  const lines = tokenizeSource(source);
  if (lines.length === 0) return [];
  if (lines[0].indent !== 0) syntax(lines[0].tokens[0].location, "program_must_start_at_zero");
  const parsed = parseBlock(lines, 0, 0);
  if (parsed.index !== lines.length) syntax(lines[parsed.index].tokens[0].location, "unexpected_indentation");
  return parsed.block;
}

function parseProgram(source: string): Program {
  const lines = tokenizeSource(source);
  const handlers: EventHandlers = { click: null, drag: new Map() };
  const eventIndex = lines.findIndex((line) => line.indent === 0 && line.tokens.length === 2 && line.tokens[0].text === "events" && line.tokens[1].text === ":");
  if (eventIndex < 0) return { statements: parseSource(source), handlers };
  const initial = lines.slice(0, eventIndex);
  const initialBlock = initial.length === 0 ? { block: [] as Block, index: 0 } : parseBlock(initial, 0, 0);
  if (initialBlock.index !== initial.length) syntax(lines[initialBlock.index].tokens[0].location, "unexpected_indentation");
  const sequential = initialBlock.block;
  let index = eventIndex + 1;
  while (index < lines.length) {
    const header = lines[index];
    if (header.indent !== 1) syntax(header.tokens[0].location, "unexpected_indentation");
    let key: "click" | string;
    if (header.tokens.length === 2 && header.tokens[0].text === "on_click" && header.tokens[1].text === ":") {
      if (handlers.click !== null) syntax(header.tokens[0].location, "expected_statement");
      key = "click";
    } else if (header.tokens.length === 5 && header.tokens[0].text === "on_drag" && header.tokens[1].text === "(" && header.tokens[2].kind === "identifier" && header.tokens[3].text === ")" && header.tokens[4].text === ":") {
      key = header.tokens[2].text;
      if (handlers.drag.has(key)) syntax(header.tokens[0].location, "expected_statement");
    } else syntax(header.tokens[0].location, "expected_statement");
    const body = requireBody(lines, index, 1);
    const block = body.block;
    const validate = (statements: Block) => {
      for (const statement of statements) {
        if (statement.kind === "assignment" && statement.property === undefined && ["click_x", "click_y", "drag_x", "drag_y"].includes(statement.name)) syntax(statement.location, "only_simple_assignment");
        if (statement.kind === "if") { statement.clauses.forEach((clause) => validate(clause.body)); if (statement.elseBody) validate(statement.elseBody); }
        if (statement.kind === "for" || statement.kind === "while") validate(statement.body);
      }
    };
    validate(block);
    if (key === "click") handlers.click = block; else handlers.drag.set(key, block);
    index = body.index;
  }
  return { statements: sequential, handlers };
}

type BlockFrame = { kind: "block"; statements: Block; index: number };
type BranchFrame = { kind: "branch" };
type ForFrame = { kind: "for"; name: string; current: number; stop: number; step: number; body: Block; location: SourceLocation };
type WhileFrame = { kind: "while"; condition: Expr; body: Block; location: SourceLocation };
type EventEndFrame = { kind: "event-end" };
type Frame = BlockFrame | BranchFrame | ForFrame | WhileFrame | EventEndFrame;
type PendingInput = { name: string; wrapper: InputExpression["wrapper"]; location: SourceLocation };

function valueType(value: RuntimeValue): RuntimeValueType {
  return typeof value === "number" ? "number" : typeof value === "string" ? "string" : typeof value === "boolean" ? "boolean" : "sprite";
}

function display(value: RuntimeValue): string {
  return typeof value === "boolean" ? (value ? "True" : "False") : typeof value === "object" ? `Sprite(${value.path})` : String(value);
}

function typed(value: RuntimeValue): TypedValue {
  return { type: valueType(value), value: display(value) };
}

function sameKind(left: RuntimeValue, right: RuntimeValue): boolean {
  return valueType(left) === valueType(right);
}

export class Interpreter {
  private readonly variables = new Map<string, RuntimeValue>();
  private readonly frames: Frame[];
  private pendingInput: PendingInput | null = null;
  private statements = 0;
  private graphicsCommands = 0;
  private outputCharacters = 0;
  private outputTruncated = false;
  private nextSpriteId = 1;
  private readonly assets: Map<string, AssetDescriptor>;
  private pressedKeys = new Set<string>();
  private pendingGraphics: GraphicsCommand | undefined;
  private handlers: EventHandlers;
  private interactive = false;
  private activeEvent: PointerEvent | null = null;
  private eventQueue: PointerEvent[] = [];
  private activeLoop = false;
  private pendingAudio: AudioCommand | undefined;

  constructor(source: string, assets: AssetDescriptor[] = []) {
    const program = parseProgram(source);
    this.frames = [{ kind: "block", statements: program.statements, index: 0 }];
    this.handlers = program.handlers;
    this.assets = new Map(assets.map((asset) => [asset.path, asset]));
  }

  setKeys(keys: string[]): void { this.pressedKeys = new Set(keys); }

  get hasPendingInput(): boolean {
    return this.pendingInput !== null;
  }
  get isSleeping(): boolean { return this.pendingSleep; }
  get isInteractive(): boolean { return this.interactive; }
  get registeredDragSpriteIds(): number[] {
    const ids: number[] = [];
    for (const name of this.handlers.drag.keys()) {
      const value = this.variables.get(name);
      if (typeof value === "object" && !value.removed) ids.push(value.id);
    }
    return ids;
  }
  get hasActiveLoop(): boolean { return this.activeLoop; }
  receivePointer(event: PointerEvent): void {
    if (!this.interactive) return;
    if (event.type === "drag" && !this.registeredDragSpriteIds.includes(event.spriteId)) return;
    if (event.type === "drag") {
      const prior = this.eventQueue.findIndex((item) => item.type === "drag" && item.spriteId === event.spriteId);
      if (prior >= 0) this.eventQueue[prior] = event;
      else this.eventQueue.push(event);
    } else if (this.eventQueue.filter((item) => item.type === "click").length < 32) this.eventQueue.push(event);
  }
  private pendingSleep = false;

  get snapshot(): VariableSnapshot[] {
    return [...this.variables].map(([name, value]) => ({ name, type: valueType(value), value: display(value) }));
  }

  step(): InterpreterStep {
    if (this.pendingInput !== null) {
      return { kind: "waiting-input", line: this.pendingInput.location.line, prompt: "", snapshot: this.snapshot, changes: [], outputTruncated: this.outputTruncated };
    }
    try {
      return this.advance();
    } catch (error: unknown) {
      return this.errorResult(error);
    }
  }

  submitInput(text: string): InterpreterStep {
    if (this.pendingInput === null) {
      return this.errorResult(new InterpreterError("runtime", { line: 1, column: 1 }, "no_input_pending"));
    }
    const pending = this.pendingInput;
    this.pendingInput = null;
    try {
      const value = pending.wrapper === "input" || pending.wrapper === "str"
        ? text
        : this.convertInput(text, pending.wrapper, pending.location);
       const changes = this.assign(pending.name, value, pending.location);
      return { kind: "step", line: pending.location.line, output: "", changes, outputTruncated: this.outputTruncated };
    } catch (error: unknown) {
      return this.errorResult(error);
    }
  }

  private advance(): InterpreterStep {
    this.pendingSleep = false;
    while (true) {
      const frame = this.frames[this.frames.length - 1];
      if (frame === undefined) {
        if (!this.interactive && (this.handlers.click !== null || this.handlers.drag.size > 0 || this.activeLoop)) {
          this.validateDragHandlers();
          this.interactive = true;
        }
        if (this.interactive) {
          const event = this.eventQueue.shift();
          if (event === undefined) return { kind: "event-idle", snapshot: this.snapshot, changes: [], outputTruncated: this.outputTruncated };
          const block = event.type === "click" ? this.handlers.click : [...this.handlers.drag].find(([name]) => {
            const sprite = this.variables.get(name);
            return typeof sprite === "object" && !sprite.removed && sprite.id === event.spriteId;
          })?.[1];
          if (block === undefined || block === null) continue;
          this.statements = 0;
          this.graphicsCommands = 0;
          this.activeEvent = event;
          this.frames.push({ kind: "event-end" }, { kind: "block", statements: block, index: 0 });
          continue;
        }
        return { kind: "terminal", status: "completed", snapshot: this.snapshot, changes: [], outputTruncated: this.outputTruncated };
      }
      if (frame.kind === "event-end") { this.frames.pop(); this.activeEvent = null; continue; }
      if (frame.kind === "block") {
        if (frame.index >= frame.statements.length) {
          this.frames.pop();
          continue;
        }
        const statement = frame.statements[frame.index];
        frame.index += 1;
        return this.execute(statement);
      }
      if (frame.kind === "branch") {
        this.frames.pop();
        continue;
      }
      if (frame.kind === "for") {
        const next = frame.current;
        if ((frame.step > 0 && next >= frame.stop) || (frame.step < 0 && next <= frame.stop)) {
          this.frames.pop();
          continue;
        }
        frame.current += frame.step;
         const changes = this.assign(frame.name, next, frame.location);
        this.countStatement(frame.location);
        this.frames.push({ kind: "block", statements: frame.body, index: 0 });
        return this.stepResult(frame.location.line, "", changes);
      }
      if (frame.kind === "while") {
        const condition = this.booleanValue(this.evaluate(frame.condition), frame.location);
        this.countStatement(frame.location);
        if (!condition) {
          this.frames.pop();
          continue;
        }
        this.frames.push({ kind: "block", statements: frame.body, index: 0 });
        return this.stepResult(frame.location.line, "", []);
      }
    }
  }

  private execute(statement: Statement): InterpreterStep {
    this.countStatement(statement.location);
    if (statement.kind === "assignment") {
      if (statement.property === undefined && ["click_x", "click_y", "drag_x", "drag_y"].includes(statement.name)) runtime(statement.location, "only_simple_assignment");
      if (statement.input !== null) {
        const promptValue = statement.input.prompt === null ? "" : display(this.evaluate(statement.input.prompt));
        this.ensureString(promptValue, statement.location);
        this.pendingInput = { name: statement.name, wrapper: statement.input.wrapper, location: statement.location };
        return { kind: "waiting-input", line: statement.location.line, prompt: promptValue, snapshot: this.snapshot, changes: [], outputTruncated: this.outputTruncated };
      }
        const value = this.evaluate(statement.value);
        const changes = statement.property === undefined
          ? this.assign(statement.name, value, statement.location)
          : this.assignSpriteProperty(statement.name, statement.property, value, statement.location);
        const graphics = this.pendingGraphics;
        this.pendingGraphics = undefined;
        return this.stepResult(statement.location.line, "", changes, graphics);
    }
    if (statement.kind === "sleep") {
      const seconds = this.numberValue(this.evaluate(statement.value), statement.location);
      if (seconds < 0) runtime(statement.location, "sleep_negative");
      if (seconds > 60) limit(statement.location, "sleep_too_long");
      this.pendingSleep = true;
      return { kind: "sleeping", line: statement.location.line, seconds, snapshot: this.snapshot, changes: [], outputTruncated: this.outputTruncated };
    }
    if (statement.kind === "audio") {
      if (statement.name === "stop_sound") {
        this.activeLoop = false;
        this.pendingAudio = { type: "stop-sound" };
      } else {
        const pathValue = this.evaluate(statement.args[0]);
        if (typeof pathValue !== "string") runtime(statement.args[0].location, "sprite_path_must_be_string");
        const path = this.ensureString(pathValue, statement.args[0].location);
        if (!path) runtime(statement.args[0].location, "sprite_path_empty");
        const asset = this.assets.get(path);
        if (!asset || !asset.media_type.startsWith("audio/")) runtime(statement.args[0].location, "sprite_asset_missing");
        const volumeValue = statement.args[1] === undefined ? 1 : this.evaluate(statement.args[1]);
        if (typeof volumeValue !== "number" || !Number.isFinite(volumeValue) || volumeValue < 0 || volumeValue > 1) runtime(statement.args[1]?.location ?? statement.location, "number_required");
        const loop = statement.name === "play_loop";
        this.activeLoop = loop;
        this.pendingAudio = { type: loop ? "play-loop" : "play", assetId: asset.id, loop, volume: volumeValue };
      }
      const audio = this.pendingAudio;
      this.pendingAudio = undefined;
      return this.stepResult(statement.location.line, "", [], undefined, audio);
    }
    if (statement.kind === "remove-sprite") {
      const sprite = this.spriteValue(this.evaluate(statement.object), statement.location);
      if (sprite.removed) runtime(statement.location, "sprite_removed");
      sprite.removed = true;
      return this.stepResult(statement.location.line, "", [], this.emitGraphics({ type: "sprite-remove", spriteId: sprite.id }, statement.location));
    }
    if (statement.kind === "print") {
      const text = statement.values.map((value) => display(this.evaluate(value))).join(" ") + "\n";
      const remaining = MAX_OUTPUT_CHARACTERS - this.outputCharacters;
      const visible = text.slice(0, Math.max(0, remaining));
      this.outputCharacters += visible.length;
      if (visible.length < text.length) this.outputTruncated = true;
      return this.stepResult(statement.location.line, visible, []);
    }
    if (statement.kind === "graphics") {
      const graphics = this.graphicsCommand(statement);
      return this.stepResult(statement.location.line, this.outputText(`${this.graphicsCallText(graphics, statement.args.length)}\n`), [], graphics);
    }
    if (statement.kind === "if") {
      let body: Block | null = null;
      let line = statement.location.line;
      for (const clause of statement.clauses) {
        line = clause.location.line;
        if (this.booleanValue(this.evaluate(clause.condition), clause.location)) {
          body = clause.body;
          break;
        }
      }
      if (body === null) body = statement.elseBody;
      if (body !== null) {
        this.frames.push({ kind: "branch" }, { kind: "block", statements: body, index: 0 });
      }
      return this.stepResult(line, "", []);
    }
    if (statement.kind === "for") {
      const values = this.rangeValues(statement.iterable, statement.location);
      if (values !== null) {
        const { start, stop, step } = values;
        if ((step > 0 && start < stop) || (step < 0 && start > stop)) {
           const changes = this.assign(statement.name, start, statement.location);
          this.frames.push({ kind: "for", name: statement.name, current: start + step, stop, step, body: statement.body, location: statement.location });
          this.frames.push({ kind: "block", statements: statement.body, index: 0 });
          return this.stepResult(statement.location.line, "", changes);
        }
        return this.stepResult(statement.location.line, "", []);
      }
      return this.stepResult(statement.location.line, "", []);
    }
    const condition = this.booleanValue(this.evaluate(statement.condition), statement.location);
    if (condition) {
      this.frames.push({ kind: "while", condition: statement.condition, body: statement.body, location: statement.location });
      this.frames.push({ kind: "block", statements: statement.body, index: 0 });
    }
    return this.stepResult(statement.location.line, "", []);
  }

  private graphicsCommand(statement: Extract<Statement, { kind: "graphics" }>): GraphicsCommand {
    const [first, second, third, fourth, fifth, sixth] = statement.args;
    if (statement.name === "clear") {
      return this.emitGraphics({ type: "clear", color: first === undefined ? "white" : this.graphicsColor(first) }, statement.location);
    }
    if (statement.name === "line") {
      return this.emitGraphics({
        type: "line",
        x1: this.graphicsNumber(first),
        y1: this.graphicsNumber(second),
        x2: this.graphicsNumber(third),
        y2: this.graphicsNumber(fourth),
        color: fifth === undefined ? "black" : this.graphicsColor(fifth),
        width: sixth === undefined ? 2 : this.graphicsWidth(sixth),
      }, statement.location);
    }
    if (statement.name === "rectangle") {
      return this.emitGraphics({
        type: "rectangle",
        x: this.graphicsNumber(first),
        y: this.graphicsNumber(second),
        width: this.graphicsDimension(third),
        height: this.graphicsDimension(fourth),
        color: fifth === undefined ? "black" : this.graphicsColor(fifth),
        filled: sixth === undefined ? false : this.graphicsBoolean(sixth),
      }, statement.location);
    }
    if (statement.name === "circle") {
      return this.emitGraphics({
        type: "circle",
        x: this.graphicsNumber(first),
        y: this.graphicsNumber(second),
        radius: this.graphicsDimension(third),
        color: fourth === undefined ? "black" : this.graphicsColor(fourth),
        filled: fifth === undefined ? false : this.graphicsBoolean(fifth),
      }, statement.location);
    }
    return this.emitGraphics({
      type: "ellipse",
      x: this.graphicsNumber(first),
      y: this.graphicsNumber(second),
      radiusX: this.graphicsDimension(third),
      radiusY: this.graphicsDimension(fourth),
      color: fifth === undefined ? "black" : this.graphicsColor(fifth),
      filled: sixth === undefined ? false : this.graphicsBoolean(sixth),
    }, statement.location);
  }

  private graphicsCallText(command: GraphicsCommand, argumentCount: number): string {
    let values: RuntimeValue[];
    if (command.type === "clear") {
      values = [command.color];
    } else if (command.type === "line") {
      values = [command.x1, command.y1, command.x2, command.y2, command.color, command.width];
    } else if (command.type === "rectangle") {
      values = [command.x, command.y, command.width, command.height, command.color, command.filled];
    } else if (command.type === "circle") {
      values = [command.x, command.y, command.radius, command.color, command.filled];
    } else if (command.type === "ellipse") {
      values = [command.x, command.y, command.radiusX, command.radiusY, command.color, command.filled];
    } else {
      values = [];
    }
    const argumentsText = values.slice(0, argumentCount).map((value) => {
      if (typeof value === "string") return JSON.stringify(value);
      if (typeof value === "boolean") return value ? "True" : "False";
      return String(value);
    }).join(", ");
    return `${command.type}(${argumentsText})`;
  }

  private graphicsNumber(value: Expr): number {
    return this.finite(this.numberValue(this.evaluate(value), value.location), value.location);
  }

  private graphicsDimension(value: Expr): number {
    const number = this.graphicsNumber(value);
    if (number <= 0) runtime(value.location, "graphics_dimension_positive");
    return number;
  }

  private graphicsWidth(value: Expr): number {
    const number = this.graphicsDimension(value);
    if (number > 100) runtime(value.location, "line_width_too_large");
    return number;
  }

  private graphicsColor(value: Expr): string {
    const evaluated = this.evaluate(value);
    if (typeof evaluated !== "string") runtime(value.location, "color_string_required");
    const color = this.ensureString(evaluated, value.location);
    const namedColors = ["black", "white", "red", "green", "blue", "yellow", "orange", "purple", "pink", "brown", "gray", "cyan"];
    if (!namedColors.includes(color) && !/^#[0-9A-Fa-f]{6}$/.test(color)) runtime(value.location, "unsupported_color");
    return color;
  }

  private graphicsBoolean(value: Expr): boolean {
    return this.booleanValue(this.evaluate(value), value.location);
  }

  private emitGraphics(command: GraphicsCommand, location: SourceLocation): GraphicsCommand {
    this.graphicsCommands += 1;
    if (this.graphicsCommands > MAX_GRAPHICS_COMMANDS) limit(location, "graphics_command_limit");
    return command;
  }

  private outputText(text: string): string {
    const remaining = MAX_OUTPUT_CHARACTERS - this.outputCharacters;
    const visible = text.slice(0, Math.max(0, remaining));
    this.outputCharacters += visible.length;
    if (visible.length < text.length) this.outputTruncated = true;
    return visible;
  }

  private rangeValues(iterable: Expr, location: SourceLocation): { start: number; stop: number; step: number } {
    if (iterable.kind !== "call" || iterable.name !== "range") runtime(location, "only_range_in_for");
    const args = iterable.args.map((arg) => this.numberValue(this.evaluate(arg), arg.location));
    if (args.some((arg) => !Number.isInteger(arg))) runtime(location, "range_arguments_integer");
    const start = args.length === 1 ? 0 : args[0];
    const stop = args.length === 1 ? args[0] : args[1];
    const step = args.length === 3 ? args[2] : 1;
    if (step === 0) runtime(location, "range_step_zero");
    return { start, stop, step };
  }

  private evaluate(value: Expr): RuntimeValue {
    if (value.kind === "literal") {
      if (typeof value.value === "string") this.ensureString(value.value, value.location);
      return value.value;
    }
    if (value.kind === "variable") {
      if (this.activeEvent !== null) {
        const eventValues: Record<string, number> = this.activeEvent.type === "click"
          ? { click_x: this.activeEvent.x, click_y: this.activeEvent.y }
          : { drag_x: this.activeEvent.x, drag_y: this.activeEvent.y };
        if (Object.prototype.hasOwnProperty.call(eventValues, value.name)) return eventValues[value.name];
      }
      const current = this.variables.get(value.name);
      if (current === undefined) runtime(value.location, "variable_not_defined", { name: value.name });
      return current;
    }
    if (value.kind === "member") {
      const sprite = this.spriteValue(this.evaluate(value.object), value.location);
      if (sprite.removed) runtime(value.location, "sprite_removed");
      if (value.name === "width") runtime(value.location, "sprite_width_unavailable");
      if (value.name === "height") runtime(value.location, "sprite_height_unavailable");
      if (!["center_x", "center_y", "angle", "scale", "alpha", "visible"].includes(value.name)) runtime(value.location, "unsupported_sprite_member");
      return sprite[value.name as "center_x" | "center_y" | "angle" | "scale" | "alpha" | "visible"];
    }
    if (value.kind === "call") {
      if (value.name === "Sprite") {
        if (value.args.length !== 1) runtime(value.location, "sprite_requires_one_argument");
        const pathValue = this.evaluate(value.args[0]);
        if (typeof pathValue !== "string") runtime(value.location, "sprite_path_must_be_string");
        const path = this.ensureString(pathValue, value.location);
        if (path.length === 0) runtime(value.location, "sprite_path_empty");
        const asset = this.assets.get(path);
        if (asset === undefined || !["image/png", "image/jpeg", "image/gif", "image/webp"].includes(asset.media_type)) runtime(value.location, "sprite_asset_missing");
        const sprite: SpriteValue = { kind: "sprite", id: this.nextSpriteId++, assetId: asset.id, path, center_x: 400, center_y: 225, angle: 0, scale: 1, alpha: 255, visible: true, width: null, height: null, removed: false };
        this.pendingGraphics = this.emitGraphics({ type: "sprite-create", spriteId: sprite.id, assetId: sprite.assetId, path, center_x: 400, center_y: 225, angle: 0, scale: 1, alpha: 255, visible: true }, value.location);
        return sprite;
      }
      if (value.name === "key_pressed") {
        if (value.args.length !== 1) runtime(value.location, "key_pressed_requires_one_argument");
        const nameValue = this.evaluate(value.args[0]);
        if (typeof nameValue !== "string") runtime(value.location, "key_name_must_be_string");
        const name = this.ensureString(nameValue, value.location);
        const normalized = /^[A-Za-z]$/.test(name) ? name.toLowerCase() : name;
        if (!/^(left|right|up|down|space|enter|escape|[a-z0-9])$/.test(normalized)) runtime(value.location, "unsupported_key_name");
        return this.pressedKeys.has(normalized);
      }
      runtime(value.location, "unsupported_call", { name: value.name });
    }
    if (value.kind === "unary") {
      const operand = this.evaluate(value.operand);
      if (value.operator === "not") return !this.booleanValue(operand, value.location);
      const number = this.numberValue(operand, value.location);
      return value.operator === "-" ? this.finite(number * -1, value.location) : number;
    }
    if (value.operator === "and" || value.operator === "or") {
      const left = this.booleanValue(this.evaluate(value.left), value.left.location);
      if (value.operator === "and" && !left) return false;
      if (value.operator === "or" && left) return true;
      return this.booleanValue(this.evaluate(value.right), value.right.location);
    }
    const left = this.evaluate(value.left);
    const right = this.evaluate(value.right);
    if (["==", "!=", "<", "<=", ">", ">="].includes(value.operator)) {
      if (!sameKind(left, right)) runtime(value.location, "incompatible_types");
      if (typeof left === "number" && typeof right === "number") {
        return this.compareNumbers(left, right, value.operator);
      }
      if (typeof left === "string" && typeof right === "string") {
        return this.compareNumbers(left < right ? -1 : left > right ? 1 : 0, 0, value.operator);
      }
      if (value.operator === "==") return left === right;
      if (value.operator === "!=") return left !== right;
      runtime(value.location, "boolean_only_equality");
    }
    if (value.operator === "+") {
      if (typeof left === "number" && typeof right === "number") return this.finite(left + right, value.location);
      if (typeof left === "string" && typeof right === "string") return this.ensureString(left + right, value.location);
      runtime(value.location, "plus_requires_matching_types");
    }
    const leftNumber = this.numberValue(left, value.location);
    const rightNumber = this.numberValue(right, value.location);
    if ((value.operator === "/" || value.operator === "//" || value.operator === "%") && rightNumber === 0) {
      runtime(value.location, "division_by_zero");
    }
    if (value.operator === "-") return this.finite(leftNumber - rightNumber, value.location);
    if (value.operator === "*") return this.finite(leftNumber * rightNumber, value.location);
    if (value.operator === "/") return this.finite(leftNumber / rightNumber, value.location);
    if (value.operator === "//") return this.finite(Math.floor(leftNumber / rightNumber), value.location);
    return this.finite(leftNumber - Math.floor(leftNumber / rightNumber) * rightNumber, value.location);
  }

  private compareNumbers(left: number, right: number, operator: string): boolean {
    if (operator === "==") return left === right;
    if (operator === "!=") return left !== right;
    if (operator === "<") return left < right;
    if (operator === "<=") return left <= right;
    if (operator === ">") return left > right;
    return left >= right;
  }

  private assign(name: string, value: RuntimeValue, location: SourceLocation): VariableChange[] {
      if (["click_x", "click_y", "drag_x", "drag_y"].includes(name)) runtime(location, "only_simple_assignment");
     if (typeof value === "string") this.ensureString(value, location);
    const previous = this.variables.get(name);
    this.variables.set(name, value);
    const current = typed(value);
    return [{ name, previous: previous === undefined ? null : typed(previous), current, kind: previous === undefined ? "created" : "changed" }];
   }

  private spriteValue(value: RuntimeValue, location: SourceLocation): SpriteValue {
    if (typeof value !== "object") runtime(location, "sprite_value_required");
    return value;
  }

  private assignSpriteProperty(name: string, property: string, value: RuntimeValue, location: SourceLocation): VariableChange[] {
    const sprite = this.spriteValue(this.variables.get(name) ?? runtime(location, "variable_not_defined", { name }), location);
    if (sprite.removed) runtime(location, "sprite_removed");
    if (!["center_x", "center_y", "angle", "scale", "alpha", "visible"].includes(property)) runtime(location, "sprite_property_read_only", { property });
    if (property === "visible") this.booleanValue(value, location);
    else {
      const number = this.finite(this.numberValue(value, location), location);
      if (property === "scale" && number <= 0) runtime(location, "sprite_scale_positive");
      if (property === "alpha" && (!Number.isInteger(number) || number < 0 || number > 255)) runtime(location, "sprite_alpha_range");
    }
    const previous = (sprite as unknown as Record<string, RuntimeValue>)[property];
    (sprite as unknown as Record<string, unknown>)[property] = value;
    this.pendingGraphics = this.emitGraphics({ type: "sprite-update", spriteId: sprite.id, center_x: sprite.center_x, center_y: sprite.center_y, angle: sprite.angle, scale: sprite.scale, alpha: sprite.alpha, visible: sprite.visible }, location);
    return [{ name, previous: typed(previous), current: typed(value), kind: "changed", property }];
  }

  private convertInput(text: string, wrapper: "int" | "float", location: SourceLocation): number {
    const trimmed = text.trim();
    if (trimmed.length === 0) runtime(location, "invalid_conversion", { wrapper });
    if (wrapper === "int" && !/^[+-]?\d+$/.test(trimmed)) runtime(location, "invalid_conversion", { wrapper });
    if (wrapper === "float" && !/^[+-]?(?:(?:\d+(?:\.\d*)?)|(?:\.\d+))(?:[eE][+-]?\d+)?$/.test(trimmed)) runtime(location, "invalid_conversion", { wrapper });
    const value = Number(trimmed);
    if (!Number.isFinite(value) || (wrapper === "int" && !Number.isInteger(value))) runtime(location, "invalid_conversion", { wrapper });
    return value;
  }

  private booleanValue(value: RuntimeValue, location: SourceLocation): boolean {
    if (typeof value !== "boolean") runtime(location, "boolean_required");
    return value;
  }

  private numberValue(value: RuntimeValue, location: SourceLocation): number {
    if (typeof value !== "number") runtime(location, "number_required");
    return value;
  }

  private finite(value: number, location: SourceLocation): number {
    if (!Number.isFinite(value)) runtime(location, "result_not_finite");
    return value;
  }

  private ensureString(value: string, location: SourceLocation): string {
    if (value.length > MAX_STRING_CHARACTERS) limit(location, "string_limit");
    return value;
  }

  private countStatement(location: SourceLocation): void {
    this.statements += 1;
    if (this.statements > MAX_STATEMENTS) limit(location, "statement_limit");
  }

  private stepResult(line: number, output: string, changes: VariableChange[], graphics?: GraphicsCommand, audio?: AudioCommand): InterpreterStep {
    return {
      kind: "step",
      line,
      output,
      changes,
      outputTruncated: this.outputTruncated,
      ...(graphics === undefined ? {} : { graphics }),
      ...(audio === undefined ? {} : { audio }),
    };
  }

  private validateDragHandlers(): void {
    for (const [name, block] of this.handlers.drag) {
      const value = this.variables.get(name);
      if (typeof value !== "object" || value.removed) runtime(block[0]?.location ?? { line: 1, column: 1 }, "sprite_value_required");
    }
  }

  private errorResult(error: unknown): InterpreterStep {
    const issue = error instanceof InterpreterError
      ? error
      : new InterpreterError("runtime", { line: 1, column: 1 }, "execution_failed");
    return {
      kind: "terminal",
      status: issue.category === "limit" ? "limit-error" : issue.category === "syntax" ? "syntax-error" : "runtime-error",
      error: issue.message,
      line: issue.line,
      diagnostic: { category: issue.category, code: issue.code, params: issue.params, line: issue.line, column: issue.column },
      snapshot: this.snapshot,
      changes: [],
      outputTruncated: this.outputTruncated,
    };
  }
}
