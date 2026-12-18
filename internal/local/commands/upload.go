package commands

import (
	"context"
	"errors"
	"os"

	"github.com/lightsagehq/lightsage-cli/internal/config"
	"github.com/lightsagehq/lightsage-cli/internal/local/capture"
	"github.com/lightsagehq/lightsage-cli/internal/local/hosted"
	"github.com/lightsagehq/lightsage-cli/internal/local/store"
	"github.com/lightsagehq/lightsage-cli/internal/local/types"
	"github.com/spf13/cobra"
)

const transcriptWarning = "Uploading transcripts. Known secrets are replaced with ***, but transcripts can still hold other secrets, " +
	"private code or customer data your agents saw. Upload without --include-transcripts to send only the scorecard, verdicts, findings and answers."

func apiKeyFromConfig(cmd *cobra.Command) string {
	key, _ := config.ResolveSecurityCredential(cmd, "lightsage-api-key-auth")
	return key
}

func apiURLFromFlags(cmd *cobra.Command) string {
	if f := cmd.Flags().Lookup("server-url"); f != nil && f.Value.String() != "" {
		return f.Value.String()
	}
	return os.Getenv("LIGHTSAGE_API_URL")
}

func hostedDeps(cmd *cobra.Command, d Deps) hosted.Deps {
	return hosted.Deps{APIKey: d.APIKey(cmd), APIURL: d.APIURL(cmd), Version: d.Version, HTTP: d.HTTP}
}

// canUpload checks there's an API key to upload with. flag says the upload was asked for with --upload rather than the upload command.
func canUpload(cmd *cobra.Command, d Deps, flag bool) error {
	if d.APIKey(cmd) == "" {
		if flag {
			return setupError("--upload needs a Lightsage API key. Run `lightsage auth login` first, or drop --upload: local runs don't need an account")
		}
		return setupError("Uploading needs a Lightsage API key. Run `lightsage auth login` first, or set LIGHTSAGE_API_KEY. Local runs don't need an account; only uploading does")
	}
	if _, err := hosted.APIURL(d.APIURL(cmd)); err != nil {
		return usageError("%s", err.Error())
	}
	return nil
}

// uploadSecrets are the values of the secrets lightsage.yaml names, and the API key.
func uploadSecrets(cmd *cobra.Command, cfg *types.Config, d Deps) []string {
	out := []string{d.APIKey(cmd)}
	for _, name := range cfg.Secrets {
		if v := d.Env[name]; v != "" {
			out = append(out, v)
		}
	}
	return out
}

func uploadSession(ctx context.Context, cmd *cobra.Command, st *store.Store, sessionID string, cfg *types.Config, includeTranscripts bool, d Deps) (hosted.Uploaded, bool, error) {
	session, err := st.ReadSession(sessionID)
	if err != nil {
		return hosted.Uploaded{}, false, storeError(err)
	}
	card, err := st.ReadScorecard(sessionID)
	if err != nil {
		return hosted.Uploaded{}, false, storeError(err)
	}
	if card == nil {
		return hosted.Uploaded{}, false, usageError("Session %s has no scorecard, so there's nothing to upload. Run lightsage judge %s to score it", sessionID, sessionID)
	}
	results, err := st.ReadResults(sessionID)
	if err != nil {
		return hosted.Uploaded{}, false, storeError(err)
	}
	var transcripts map[string][]types.Event
	if includeTranscripts {
		info(cmd, "%s", transcriptWarning)
		transcripts = map[string][]types.Event{}
	}
	answers := map[string]string{}
	for _, r := range results {
		answerNeeded := r.Run.Kind == types.Discovery || r.Run.Kind == types.Preference
		if !includeTranscripts && !answerNeeded {
			continue
		}
		t, err := st.ReadTranscript(sessionID, r.Run.ID)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return hosted.Uploaded{}, false, err
		}
		if includeTranscripts {
			transcripts[r.Run.ID] = t.Events
		}
		if answerNeeded {
			answers[r.Run.ID], _, _ = capture.FinalAnswer(t)
		}
	}
	upload, skipped := hosted.BuildUpload(hosted.Input{
		Session: session, Scorecard: *card, Results: results, Brand: cfg.Brand, Version: d.Version, Transcripts: transcripts,
		Config: cfg, Answers: answers, Secrets: uploadSecrets(cmd, cfg, d),
	})
	if len(skipped) > 0 {
		info(cmd, "Leaving out %d transcript%s too large to upload: %s", len(skipped), plural(len(skipped)), join(skipped))
	}
	uploaded, created, err := hosted.UploadLocalRun(ctx, upload, hostedDeps(cmd, d))
	if err != nil {
		var he *hosted.Error
		if errors.As(err, &he) {
			if he.Config {
				return uploaded, created, usageError("%s", err.Error())
			}
			return uploaded, created, setupError("%s", err.Error())
		}
	}
	return uploaded, created, err
}

func storeError(err error) error {
	var se *store.Error
	if errors.As(err, &se) {
		return usageError("%s", se.Error())
	}
	return err
}

func uploadedText(sessionID string, created bool, run hosted.Uploaded) string {
	verb := "Uploaded"
	if !created {
		verb = "Uploaded again, replacing the earlier upload of"
	}
	return verb + " session " + sessionID + " to Lightsage (local run " + run.ID + ")."
}

func uploadAfterRun(ctx context.Context, cmd *cobra.Command, g globals, sessionID string, cfg *types.Config, includeTranscripts bool, d Deps) error {
	run, created, err := uploadSession(ctx, cmd, store.At(g.cwd), sessionID, cfg, includeTranscripts, d)
	if err != nil {
		code, _ := ExitCode(err)
		if code == 0 {
			code = ExitFailed
		}
		return &Error{Code: code, msg: err.Error() + "\nResults are saved in .lightsage/. Run `lightsage upload " + sessionID + "` to try again"}
	}
	info(cmd, "%s", uploadedText(sessionID, created, run))
	return nil
}

func latestSession(st *store.Store) (string, error) {
	sessions, err := st.ListSessions()
	if err != nil || len(sessions) == 0 {
		return "", err
	}
	return sessions[0].ID, nil
}

func newUploadCmd(d *Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "upload [session]",
		Short: "Upload a local session's scorecard, verdicts, findings and answers to Lightsage (needs lightsage auth login)",
		Args:  usageArgs(cobra.MaximumNArgs(1)),
		RunE: runE(d, func(cmd *cobra.Command, args []string, d Deps) error {
			g := globalsOf(cmd, d)
			loaded, err := loadRunConfig(g)
			if err != nil {
				return err
			}
			if err := canUpload(cmd, d, false); err != nil {
				return err
			}
			st := store.At(g.cwd)
			id := first(args)
			if id == "" {
				if id, err = latestSession(st); err != nil {
					return err
				}
			}
			if id == "" {
				return usageError("No runs to upload yet. Run lightsage check or lightsage eval run first")
			}
			include, _ := cmd.Flags().GetBool("include-transcripts")
			run, created, err := uploadSession(cmd.Context(), cmd, st, id, loaded.Config, include, d)
			if err != nil {
				return err
			}
			return emit(cmd, map[string]any{"uploaded": true, "created": created, "session": id, "id": run.ID, "transcripts": run.HasTranscripts}, uploadedText(id, created, run))
		}),
	}
	cmd.Flags().Bool("include-transcripts", false, "also upload transcripts (they can hold secrets)")
	return cmd
}

func first(args []string) string {
	if len(args) > 0 {
		return args[0]
	}
	return ""
}

func second(args []string) string {
	if len(args) > 1 {
		return args[1]
	}
	return ""
}
