package squadcommands

import "fmt"

// SquadCommand is a validated squad operation.
type SquadCommand interface {
	// Validate checks if the command can be executed
	// Returns error if validation fails (e.g., squad doesn't exist, invalid state)
	Validate() error

	// Execute performs the command's operation
	// Returns error if execution fails
	Execute() error

	// Description returns a human-readable description of the command
	// Used for status messages and logging
	Description() string
}

// UndoableCommand is a SquadCommand whose effect can be reversed. Only combat
// movement uses undo today (CommandExecutor); the squad editor and unit
// purchase commands run through Run and keep no history.
type UndoableCommand interface {
	SquadCommand

	// Undo reverses the command's operation using state captured by Execute.
	Undo() error
}

// Run validates and executes a command without recording history.
func Run(cmd SquadCommand) *CommandResult {
	result := &CommandResult{Description: cmd.Description()}
	if err := cmd.Validate(); err != nil {
		result.Error = fmt.Sprintf("Validation failed: %v", err)
		return result
	}
	if err := cmd.Execute(); err != nil {
		result.Error = fmt.Sprintf("Execution failed: %v", err)
		return result
	}
	result.Success = true
	return result
}
