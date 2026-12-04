package slashcommands

import (
	"fmt"
	"strings"

	"github.com/bwmarrin/discordgo"
)

func init() {
	var perms int64 = discordgo.PermissionAdministrator
	cmd := &SlashCommand{
		name: "admin",
		command: &discordgo.ApplicationCommand{
			Description: "admin utility commands",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Name:        "clear-write-perms",
					Description: "b",
					Type:        discordgo.ApplicationCommandOptionSubCommand,
				},
				{
					Name:        "resolve-users",
					Description: "Resolve usernames to user IDs and mentions",
					Type:        discordgo.ApplicationCommandOptionSubCommand,
					Options: []*discordgo.ApplicationCommandOption{
						{
							Name:        "usernames",
							Description: "Newline-separated Discord usernames",
							Type:        discordgo.ApplicationCommandOptionString,
							Required:    true,
						},
					},
				},
			},
			DefaultMemberPermissions: &perms,
		},
		handler: func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			switch i.Type {
			case discordgo.InteractionApplicationCommand:
				options := i.ApplicationCommandData().Options
				if len(options) == 0 {
					s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
						Type: discordgo.InteractionResponseChannelMessageWithSource,
						Data: &discordgo.InteractionResponseData{
							Content: "No subcommand specified",
						},
					})
					return
				}

				switch options[0].Name {
				case "clear-write-perms":
					handleClearWritePerms(s, i)
				case "resolve-users":
					handleResolveUsers(s, i, options[0].Options)

				default:
					s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
						Type: discordgo.InteractionResponseChannelMessageWithSource,
						Data: &discordgo.InteractionResponseData{
							Content: fmt.Sprintf("Unknown subcommand: %s", options[0].Name),
						},
					})
				}
			}
		},
		registeredCommands: []*discordgo.ApplicationCommand{},
	}

	register(cmd)
}

func handleResolveUsers(s *discordgo.Session, i *discordgo.InteractionCreate, options []*discordgo.ApplicationCommandInteractionDataOption) {
	if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: "loading xD",
		},
	}); err != nil {
		fmt.Println("Error acknowledging resolve-users interaction:", err)
		return
	}

	if len(options) == 0 {
		respondAdminError(s, i, "No usernames specified")
		return
	}

	usernames := strings.Fields(options[0].StringValue())
	if len(usernames) == 0 {
		respondAdminError(s, i, "No usernames specified")
		return
	}

	lines := make([]string, 0, len(usernames))
	for _, username := range usernames {
		members, err := s.GuildMembersSearch(i.GuildID, username, 100)
		if err != nil {
			respondAdminError(s, i, fmt.Sprintf("Error searching for %q: %v", username, err))
			return
		}

		var resolved *discordgo.Member
		for _, member := range members {
			if member.User != nil && strings.EqualFold(member.User.Username, username) {
				resolved = member
				break
			}
		}

		matchedByDisplayName := false
		if resolved == nil {
			for _, member := range members {
				if member.User == nil {
					continue
				}
				if strings.EqualFold(member.Nick, username) || strings.EqualFold(member.User.GlobalName, username) {
					resolved = member
					matchedByDisplayName = true
					break
				}
			}
		}

		if resolved == nil || resolved.User == nil {
			lines = append(lines, fmt.Sprintf("%s: not found", username))
			continue
		}

		note := ""
		if matchedByDisplayName {
			note = " (matched by display name)"
		}
		lines = append(lines, fmt.Sprintf("%s `%s` <@%s>%s", username, resolved.User.ID, resolved.User.ID, note))
	}

	respondAdminResult(s, i, strings.Join(lines, "\n"))
}

func respondAdminError(s *discordgo.Session, i *discordgo.InteractionCreate, message string) {
	respondAdminResult(s, i, message)
}

func respondAdminResult(s *discordgo.Session, i *discordgo.InteractionCreate, message string) {
	if _, err := s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
		Content: &message,
	}); err != nil {
		fmt.Println("Error editing resolve-users interaction response:", err)
	}
}

func handleClearWritePerms(s *discordgo.Session, i *discordgo.InteractionCreate) {
	const dryRun = false

	channel, err := s.Channel(i.ChannelID)
	if err != nil {
		s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseChannelMessageWithSource,
			Data: &discordgo.InteractionResponseData{
				Content: fmt.Sprintf("Error getting channel: %v", err),
			},
		})
		return
	}

	updated := 0

	for _, overwrite := range channel.PermissionOverwrites {
		if overwrite.Type != discordgo.PermissionOverwriteTypeMember {
			continue
		}

		if (overwrite.Allow & discordgo.PermissionSendMessages) != 0 {
			// remove send message permission
			newAllow := overwrite.Allow & ^discordgo.PermissionSendMessages

			if dryRun {
				fmt.Println("Would have removed send message perms from", overwrite.ID)
			} else {
				fmt.Println("Removing channel send message perms from", overwrite.ID)
				err := s.ChannelPermissionSet(channel.ID, overwrite.ID, overwrite.Type, newAllow, overwrite.Deny)
				if err != nil {
					fmt.Printf("Error updating permission for %s: %v\n", overwrite.ID, err)
					continue
				}
			}

			updated++
		}
	}

	message := fmt.Sprintf("Cleared write permissions for %d user(s)", updated)
	s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: message,
		},
	})
}
