package cli

import (
	"time"

	"github.com/spf13/cobra"

	"mailio/internal/api"
)

func adminCmd() *cobra.Command {
	cmd := group(&cobra.Command{Use: "admin", Short: "Get into the admin interface"})
	cmd.AddCommand(adminResetCmd(), adminInviteCmd())
	return cmd
}

// adminResetCmd is how somebody locked out gets back in. Without a name it prints an admin link,
// which asks for a name and a password; with one it resets that admin as Reset password… does.
// Either token is readable exactly once, so a lost link is reissued rather than recovered.
func adminResetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "reset [name]",
		Short: "Print a link that makes an admin or sets a password, or that resets the named admin's",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, st, _, err := setup()
			if err != nil {
				return err
			}
			defer st.Close()

			if len(args) == 0 {
				token, expires, err := st.CreateAdminLink(cmd.Context())
				if err != nil {
					return err
				}
				cmd.Println(cfg.Link(api.AdminLinkPath(token)))
				cmd.PrintErrf("good until %s, once; any earlier link no longer works\n", expires.Format(time.RFC3339))
				return nil
			}
			a, err := st.AdminByName(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			token, expires, err := st.ResetAdmin(cmd.Context(), a.ID)
			if err != nil {
				return err
			}
			cmd.Println(cfg.Link(api.InvitationPath(token)))
			cmd.PrintErrf("good until %s, once; %s's password no longer works and their sessions have ended\n",
				expires.Format(time.RFC3339), a.Name)
			return nil
		},
	}
}

// adminInviteCmd adds an admin by name, as Add admin does.
func adminInviteCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "invite <name>",
		Short: "Add an admin by name and print the link they set their password from",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, st, _, err := setup()
			if err != nil {
				return err
			}
			defer st.Close()

			a, token, err := st.InviteAdmin(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			cmd.Println(cfg.Link(api.InvitationPath(token)))
			cmd.PrintErrf("good until %s, once, for %s\n", a.InvitationExpires.Format(time.RFC3339), a.Name)
			return nil
		},
	}
}
