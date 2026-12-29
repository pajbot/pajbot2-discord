package slashcommands

import (
	"fmt"

	"github.com/bwmarrin/discordgo"
	"github.com/pajbot/pajbot2-discord/internal/roles"
	"github.com/pajbot/pajbot2-discord/pkg/utils"
)

func init() {
	cmd := &SlashCommand{
		name: "wow",
		command: &discordgo.ApplicationCommand{
			Description: "WoW utility commands",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionSubCommand,
					Name:        "grant-role",
					Description: "Grant the WoW raider role to a user",
					Options: []*discordgo.ApplicationCommandOption{
						{
							Type:        discordgo.ApplicationCommandOptionUser,
							Name:        "user",
							Description: "User to grant the WoW raider role to",
							Required:    true,
						},
					},
				},
			},
		},
		handler: func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			options := i.ApplicationCommandData().Options
			if len(options) == 0 {
				respondWowError(s, i, "No subcommand specified")
				return
			}

			switch options[0].Name {
			case "grant-role":
				wowGrantRole(s, i, options[0].Options)
			default:
				respondWowError(s, i, fmt.Sprintf("Unknown subcommand: %s", options[0].Name))
			}
		},
	}

	register(cmd)
}

func wowGrantRole(s *discordgo.Session, i *discordgo.InteractionCreate, options []*discordgo.ApplicationCommandInteractionDataOption) {
	if i.Member == nil || i.Member.User == nil {
		respondWowError(s, i, "Unable to identify the user running this command")
		return
	}

	hasAccess, err := utils.MemberInRoles(s, i.GuildID, i.Member.User.ID, "wow-raid-leader")
	if err != nil {
		respondWowError(s, i, fmt.Sprintf("Error checking WoW raid leader role: %s", err))
		return
	}
	if !hasAccess {
		respondWowError(s, i, "You don't have permission to use this command")
		return
	}

	if len(options) == 0 {
		respondWowError(s, i, "No user specified")
		return
	}

	target := options[0].UserValue(s)
	if target == nil {
		respondWowError(s, i, "An invalid user was specified")
		return
	}

	if err := roles.Grant(s, i.GuildID, target.ID, "wow-raider"); err != nil {
		respondWowError(s, i, fmt.Sprintf("Error granting WoW raider role: %s", err))
		return
	}

	s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: fmt.Sprintf("Granted the WoW raider role to <@%s>", target.ID),
		},
	})
}

func respondWowError(s *discordgo.Session, i *discordgo.InteractionCreate, message string) {
	if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: message,
		},
	}); err != nil {
		fmt.Printf("Error responding to /wow: %s\n", err)
	}
}
