package catalog

func tr(fr, en string) Text { return Text{"fr": fr, "en": en} }

// Example joue le registre rempli au démarrage : deux services, trois types de nœud et les opérateurs de l'ADR 0007.
func Example() Document {
	return Document{
		SchemaVersion: SchemaVersion,
		Languages:     []string{"fr", "en"},
		Services:      []Service{github(), discord()},
		ConditionOperators: map[string][]Operator{
			"string": {op("equals", true, "est égal à", "equals"), op("not_equals", true, "est différent de", "does not equal"),
				op("contains", true, "contient", "contains"), op("not_contains", true, "ne contient pas", "does not contain"),
				op("is_empty", false, "est vide", "is empty"), op("is_not_empty", false, "n'est pas vide", "is not empty")},
			"string_list": {op("contains", true, "contient", "contains"), op("not_contains", true, "ne contient pas", "does not contain"),
				op("is_empty", false, "est vide", "is empty"), op("is_not_empty", false, "n'est pas vide", "is not empty")},
			"number":   ordered(),
			"datetime": ordered(),
			"boolean":  {op("is_true", false, "est vrai", "is true"), op("is_false", false, "est faux", "is false")},
		},
	}
}

func op(id string, operand bool, fr, en string) Operator {
	return Operator{ID: id, Operand: operand, Name: tr(fr, en)}
}

func ordered() []Operator {
	return []Operator{op("equals", true, "est égal à", "equals"), op("not_equals", true, "est différent de", "does not equal"),
		op("greater_than", true, "est supérieur à", "is greater than"), op("less_than", true, "est inférieur à", "is less than")}
}

func github() Service {
	repo := Param{ID: "repo", Type: "string", Required: true, Name: tr("Dépôt", "Repository"),
		Description: tr("Sous la forme propriétaire/dépôt", "As owner/repository")}
	return Service{
		ID: "github", Name: tr("GitHub", "GitHub"), Subscription: "oauth2",
		Description: tr("Issues et pull requests de vos dépôts", "Issues and pull requests of your repositories"),
		Actions: []Node{{
			ID: "github.issue_opened", Name: tr("Nouvelle issue", "New issue"),
			Description: tr("Une issue est ouverte dans le dépôt", "An issue is opened in the repository"),
			Params:      []Param{repo},
			Outputs: []Output{
				{ID: "title", Type: "string", Name: tr("Titre", "Title")},
				{ID: "body", Type: "string", Optional: true, Name: tr("Description", "Body")},
				{ID: "labels", Type: "string_list", Name: tr("Labels", "Labels")},
				{ID: "number", Type: "number", Name: tr("Numéro", "Number")},
				{ID: "url", Type: "string", Name: tr("Lien", "Link")},
			},
		}},
		Reactions: []Node{{
			ID: "github.comment_issue", Name: tr("Commenter une issue", "Comment on an issue"),
			Description: tr("Ajoute un commentaire à une issue ou une pull request", "Adds a comment to an issue or a pull request"),
			Params: []Param{repo,
				{ID: "number", Type: "number", Required: true, Name: tr("Numéro", "Number"), Description: tr("Numéro de l'issue", "Issue number")},
				{ID: "text", Type: "string", Required: true, Name: tr("Texte", "Text"), Description: tr("Contenu du commentaire", "Comment content")}},
			Outputs: []Output{{ID: "comment_url", Type: "string", Name: tr("Lien du commentaire", "Comment link")}},
		}},
	}
}

func discord() Service {
	return Service{
		ID: "discord", Name: tr("Discord", "Discord"), Subscription: "none",
		Description: tr("Messages dans les salons de votre serveur", "Messages in your server's channels"),
		Actions:     []Node{},
		Reactions: []Node{{
			ID: "discord.send_message", Name: tr("Envoyer un message", "Send a message"),
			Description: tr("Publie un message dans un salon", "Posts a message in a channel"),
			Params: []Param{
				{ID: "channel", Type: "string", Required: true, Name: tr("Salon", "Channel"), Description: tr("Identifiant du salon", "Channel ID")},
				{ID: "text", Type: "string", Required: true, Name: tr("Texte", "Text"), Description: tr("Contenu du message", "Message content")}},
			Outputs: []Output{{ID: "message_url", Type: "string", Name: tr("Lien du message", "Message link")}},
		}},
	}
}
