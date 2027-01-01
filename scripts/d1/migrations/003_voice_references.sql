-- Add optional voice reference audio URLs to characters and projects.
-- Characters can store a reusable speaking voice sample (voice_audio_uri).
-- Projects can store either the character's voice or an off-screen narrator
-- voice sample (voice_audio_url) sent to HappyWan as @Audio1 / audio_urls.

ALTER TABLE character_assets ADD COLUMN voice_audio_uri TEXT;
ALTER TABLE projects ADD COLUMN voice_audio_url TEXT;
