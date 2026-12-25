package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"github.com/hongheshan-svg/aiiot/internal/character"
	entagent "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/agent"
)

const (
	greetingUsage  = "what it says when a connection stays quiet, and when a wake word is answered"
	wakeReplyUsage = "answer a wake word, with the greeting or else a short phrase"
)

// newAgentSetCmd changes a character of the tenant. A character that a user of
// the app owns is theirs to change.
func newAgentSetCmd() *cobra.Command {
	o := &operator{}
	var greeting string
	var wakeReply bool
	var set *cobra.Command
	set = o.tenantCommand("set <agent-id>", "Change a character's greeting or whether it answers a wake word",
		cobra.ExactArgs(1), func(ctx context.Context, args []string) error {
			id, err := uuid.Parse(args[0])
			if err != nil {
				return fmt.Errorf("%q is not an id", args[0])
			}
			u := o.store.Client(ctx).Agent.Update().Where(entagent.ID(id), entagent.IsTemplate(true))
			if set.Flags().Changed("greeting") {
				if len([]rune(greeting)) > character.MaxGreeting {
					return fmt.Errorf("--greeting is at most %d characters", character.MaxGreeting)
				}
				u.SetGreeting(greeting)
			}
			if set.Flags().Changed("wake-reply") {
				u.SetWakeReply(wakeReply)
			}
			if len(u.Mutation().Fields()) == 0 {
				return errors.New("give --greeting or --wake-reply")
			}
			n, err := u.Save(ctx)
			if err != nil {
				return friendly("change the character", err)
			}
			if n == 0 {
				return fmt.Errorf("there is no character %s of this tenant's own", id)
			}
			return o.print(id.String()+" changed", map[string]any{"agent_id": id})
		})
	f := set.Flags()
	f.StringVar(&greeting, "greeting", "", greetingUsage)
	f.BoolVar(&wakeReply, "wake-reply", true, wakeReplyUsage+" (--wake-reply=false to stay quiet)")
	return set
}
