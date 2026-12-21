<script lang="ts">
	interface Props {
		value?: string;
		values?: string[];
		options?: string[];
		name?: string;
		error?: string;
	}

	let {
		value = '',
		values,
		options = [],
		name = 'uplinkInterface',
		error = ''
	}: Props = $props();

	function parseInitial(raw: string, list?: string[]): string[] {
		const source = list && list.length > 0 ? list : raw.split(/[,;\n\r]+/);
		const out: string[] = [];
		for (const item of source) {
			const trimmed = item.trim();
			if (!trimmed) continue;
			const key = trimmed.toLowerCase();
			if (out.some((x) => x.toLowerCase() === key)) continue;
			out.push(trimmed);
		}
		return out;
	}

	let selected = $derived<string[]>(parseInitial(value, values));
	let customInput = $state('');
	let selectValue = $state('');

	const availableOptions = $derived(
		options.filter((opt) => !selected.some((s) => s.toLowerCase() === opt.toLowerCase()))
	);

	const groupedOptions = $derived.by(() => {
		const physical: string[] = [];
		const vlan: string[] = [];
		const bridge: string[] = [];
		for (const opt of availableOptions) {
			const low = opt.toLowerCase();
			if (low.startsWith('vlan')) vlan.push(opt);
			else if (low.startsWith('bridge')) bridge.push(opt);
			else physical.push(opt);
		}
		return { physical, vlan, bridge };
	});

	function addUplink(raw: string) {
		const parts = raw
			.split(/[,;\n\r]+/)
			.map((p) => p.trim())
			.filter(Boolean);
		if (parts.length === 0) return;

		const next = [...selected];
		for (const p of parts) {
			if (next.length >= 10) break;
			const key = p.toLowerCase();
			if (next.some((x) => x.toLowerCase() === key)) continue;
			next.push(p);
		}
		selected = next;
	}

	function removeUplink(target: string) {
		const low = target.toLowerCase();
		selected = selected.filter((item) => item.toLowerCase() !== low);
	}

	function handleSelectChange() {
		if (!selectValue) return;
		addUplink(selectValue);
		selectValue = '';
	}

	function handleAddCustom() {
		if (!customInput.trim()) return;
		addUplink(customInput);
		customInput = '';
	}

	function handleCustomKeydown(event: KeyboardEvent) {
		if (event.key === 'Enter') {
			event.preventDefault();
			handleAddCustom();
		}
	}
</script>

<div class="uplink-picker">
	<input type="hidden" {name} value={selected.join(',')} />

	{#if selected.length > 0}
		<div class="uplink-tags" aria-label="Daftar interface uplink terpilih">
			{#each selected as iface, idx (iface)}
				<span class="uplink-tag">
					<span class="uplink-tag-index">#{idx + 1}</span>
					<span class="mono">{iface}</span>
					<button
						type="button"
						class="uplink-tag-remove"
						aria-label={`Hapus uplink ${iface}`}
						onclick={() => removeUplink(iface)}
					>
						×
					</button>
				</span>
			{/each}
		</div>
	{/if}

	<div class="uplink-controls">
		{#if availableOptions.length > 0}
			<select
				class="uplink-select"
				aria-label="Pilih interface untuk ditambahkan sebagai uplink"
				bind:value={selectValue}
				onchange={handleSelectChange}
				disabled={selected.length >= 10}
			>
				<option value="">+ Pilih interface dari perangkat…</option>
				{#if groupedOptions.physical.length > 0}
					<optgroup label="Port Fisik">
						{#each groupedOptions.physical as opt (opt)}
							<option value={opt}>{opt}</option>
						{/each}
					</optgroup>
				{/if}
				{#if groupedOptions.vlan.length > 0}
					<optgroup label="VLAN">
						{#each groupedOptions.vlan as opt (opt)}
							<option value={opt}>{opt}</option>
						{/each}
					</optgroup>
				{/if}
				{#if groupedOptions.bridge.length > 0}
					<optgroup label="Bridge">
						{#each groupedOptions.bridge as opt (opt)}
							<option value={opt}>{opt}</option>
						{/each}
					</optgroup>
				{/if}
			</select>
		{/if}

		<div class="uplink-custom-row">
			<input
				type="text"
				placeholder={availableOptions.length > 0
					? 'Atau ketik manual nama interface…'
					: 'Contoh: vlan2345-PMY, ether1-isp, sfp-sfpplus2'}
				maxlength="128"
				autocomplete="off"
				bind:value={customInput}
				onkeydown={handleCustomKeydown}
				disabled={selected.length >= 10}
			/>
			<button
				type="button"
				class="btn small ghost"
				onclick={handleAddCustom}
				disabled={!customInput.trim() || selected.length >= 10}
			>
				+ Tambah
			</button>
		</div>
	</div>

	<p class="field-hint">
		Bisa menambahkan lebih dari 1 uplink (mis. ISP utama + ISP backup / IX). Throughput Laporan NOC
		hanya menjumlahkan interface uplink terpilih agar tidak terakumulasi dengan port distribusi.
		Kosongkan untuk deteksi otomatis.
	</p>
	{#if error}
		<p class="field-error">{error}</p>
	{/if}
</div>

<style>
	.uplink-picker {
		display: flex;
		flex-direction: column;
		gap: 8px;
	}

	.uplink-tags {
		display: flex;
		flex-wrap: wrap;
		gap: 7px;
	}

	.uplink-tag {
		display: inline-flex;
		align-items: center;
		gap: 6px;
		padding: 5px 8px 5px 10px;
		border: 1px solid #bfdbfe;
		border-radius: 999px;
		background: var(--primary-soft);
		color: var(--primary-strong);
		font-size: 12.5px;
		font-weight: 600;
	}

	.uplink-tag-index {
		font-size: 10.5px;
		font-weight: 700;
		opacity: 0.7;
	}

	.uplink-tag-remove {
		display: inline-grid;
		place-items: center;
		width: 18px;
		height: 18px;
		padding: 0;
		border: 0;
		border-radius: 50%;
		background: rgba(37, 99, 235, 0.14);
		color: var(--primary-strong);
		font-size: 14px;
		line-height: 1;
		cursor: pointer;
		transition: background 0.15s ease;
	}

	.uplink-tag-remove:hover {
		background: rgba(220, 38, 38, 0.18);
		color: var(--danger);
	}

	.uplink-controls {
		display: grid;
		grid-template-columns: repeat(2, minmax(0, 1fr));
		gap: 8px;
	}

	.uplink-custom-row {
		display: flex;
		align-items: stretch;
		gap: 6px;
	}

	.uplink-custom-row input {
		flex: 1 1 auto;
		min-width: 0;
	}

	@media (max-width: 640px) {
		.uplink-controls {
			grid-template-columns: 1fr;
		}
	}
</style>
