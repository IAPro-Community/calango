package core

// TemplateAgent is one agent resolved from a portable template and whether it
// is new (Create) or an identical existing one (skip).
type TemplateAgent struct {
	Agent  Agent
	Create bool
}

// InsertedTemplate reports how many routines and skills a template import wrote.
type InsertedTemplate struct {
	CreatedRoutines int
	CreatedSkills   int
}
