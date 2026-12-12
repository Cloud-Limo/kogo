package check

import (
	"fmt"

	"github.com/Cloud-Limo/kogo/syntax"
)

// Commands (spec/17-commands.md): a commands list names top-level funs of one
// shape, which the binary runs by name, each reading its flags into
// the properties of its input.

// A CommandList is a commands list as the checker read it.
type CommandList struct {
	Env      Type       // the environment every command of the list takes
	Commands []*Command // in the list's order
	Enums    []*TypeDecl
	Pkg      string // the package that declares it
}

// A Command is one entry of a commands list.
type Command struct {
	Func  *Func
	Input Type // a data class, or Unit for no flag
	// What the fun reaches, for the printed table (spec/15-operations.md
	// 15.8). It takes a Db, so no transaction is open around it. Set
	// once the program has no error.
	Reached Reached
}

var commandRole = &role{"command", "a command", []string{"db", "env", ""},
	"db: Db, env: Env, input: Input), with a data class for its input, a flag for each property, or Unit for none", "Either<String, String>"}

// commandLists checks the commands lists of the program.
func (c *checker) commandLists(program []*syntax.File) {
	lists := map[string]string{} // by package and name, where the list is first declared
	for _, f := range program {
		c.enter(f, c.pkgOf(f.Package.Name))
		for _, d := range f.Cmds {
			key := f.Package.Name + "." + d.Name
			if at, ok := lists[key]; ok {
				c.errorf(d, "duplicate", "commands %s is already declared at %s: main runs a list by its name, so rename one (spec/17-commands.md)", d.Name, at)
			} else {
				lists[key] = fmt.Sprintf("%s:%d", f.Name, d.Line)
			}
			if len(d.Funcs) == 0 {
				c.errorf(d, "command", "commands %s names no fun: name its commands, as commands %s { recordAbn } (spec/17-commands.md)", d.Name, d.Name)
			}
			l := &CommandList{Pkg: f.Package.Name}
			c.info.Commands[d] = l
			var envOf *syntax.Ident
			listed := map[string]bool{}
			seen := map[*TypeDecl]bool{}
			for _, id := range d.Funcs {
				if listed[id.Name] {
					c.errorf(id, "duplicate", "%s is already in commands %s: a command is run by its fun's name, so name it once", id.Name, d.Name)
					continue
				}
				listed[id.Name] = true
				fn, gives := c.shaped(id, commandRole)
				if fn == nil {
					continue
				}
				errs := len(c.errs)
				if gives != unknown && !is(gives, tString) {
					c.errorf(id, "command", "%s returns %s: a command returns Either<String, String>, its refusal or what it did, in words, which the binary prints (spec/17-commands.md)", id.Name, fn.Result)
				}
				if t := fn.Params[1].Type; envOf == nil {
					l.Env, envOf = t, id
					c.keptEnv(id, t)
				} else if !same(t, l.Env) {
					c.errorf(id, "command", "%s takes the environment %s, and %s takes %s: the commands of one list take one environment type (spec/17-commands.md)", id.Name, t, envOf.Name, l.Env)
				}
				input := fn.Params[2].Type
				c.flags(id, input, l, seen)
				if len(c.errs) == errs {
					l.Commands = append(l.Commands, &Command{Func: fn, Input: input})
				}
			}
		}
	}
}

// flags checks that the input of the command at id is read from
// flags: Unit, or a data class each of whose properties a flag holds
// (spec/17-commands.md). It adds the enums the input reaches to l.
func (c *checker) flags(id *syntax.Ident, input Type, l *CommandList, seen map[*TypeDecl]bool) {
	if input == unknown || is(input, tUnit) {
		return
	}
	d := named(input)
	switch {
	case d == nil || d.Kind != "data class":
		c.errorf(id, "command-input", "%s's input is a %s: a command's input is a data class, a flag for each property, or Unit for none (spec/17-commands.md)", id.Name, input)
		return
	case len(d.Params) > 0:
		c.errorf(id, "command-input", "%s's input %s has type parameters: declare its types, a flag for each property (spec/17-commands.md)", id.Name, input)
		return
	case len(d.Ctor.markers) > 0 || d.Ctor.visibility != "":
		wall := d.Ctor.visibility
		if len(d.Ctor.markers) > 0 {
			wall = "marked @" + d.Ctor.markers[0].Name
		}
		c.errorf(id, "command-input", "%s's input %s has a constructor that is %s, and no flag makes one: take the id in the input and make the value with the function that checks it (spec/17-commands.md)", id.Name, d.Name, wall)
		return
	}
	for i, p := range d.Ctor.Params {
		if d.Decl != nil && d.Decl.Params[i].Default != nil {
			c.errorf(id, "command-input", "%s's input gives %s.%s a default value, which a flag left out does not take: remove it, and make it nullable for a flag that may be left out (spec/17-commands.md)", id.Name, d.Name, p.Name)
		}
		n, _ := nonNull(p.Type).(*Named)
		switch {
		case p.Type == unknown:
		case n != nil && (is(n, tBoolean) || number(n) || is(n, tString) || n.Decl == c.prelude("Uuid") || wireTime(n.Decl)):
		case n != nil && n.Decl.Kind == "enum class" && n.Decl.Pkg != "kogo.time":
			if !seen[n.Decl] {
				seen[n.Decl] = true
				l.Enums = append(l.Enums, n.Decl)
			}
		default:
			c.errorf(id, "command-input", "%s's input holds %s.%s: %s, and a flag holds one value: a Boolean, an Int, a Long, a Double, a String, a Uuid, a LocalDate, a LocalTime or an enum, nullable for a flag that may be left out (spec/17-commands.md)", id.Name, d.Name, p.Name, p.Type)
		}
	}
}
