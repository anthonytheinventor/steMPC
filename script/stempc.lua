-- steMPC: adds finished stems to the project's sample pool. It has no controls of its own.
-- MPC connects scripts to MIDI ports only while it starts, so this one has none (the .ini names no port): it looks at a
-- small file next to itself, where the service (stemmerd) leaves its jobs. Paths and names come as hex, because
-- mpc.filesystem.Read drops spaces and line breaks. The file always exists ("0;end" when idle): a missing one would
-- make MPC log an error at every look.
local dev = stempc
local ROOTS = { "/nvme", "/storage", "/data/UserData", "/sdcard" }
local FOLDER = "/MPC Documents/Devices/steMPC/"
local IDLE_MS = 500
local TICK_MS = 150 -- one sample per tick, so the screen never stalls for long

local dir, job, doneId, waited = nil, nil, nil, 0

local function log(msg)
	print("stempc: " .. tostring(msg))
end

local function unhex(s)
	return (s:gsub("%x%x", function(h)
		return string.char(tonumber(h, 16))
	end))
end

local function popupOpen() -- loading into the project under a popup can crash MPC
	local ok, p = pcall(function()
		return mpc.engineMode.CurrentPopup.value
	end)
	return ok and p ~= nil and p ~= "" and p ~= "No Popup"
end

local function poolNames()
	local names = {}
	local ok, list = pcall(mpc.samples.GetSampleNames)
	if ok and list then
		for _, n in pairs(list) do
			names[tostring(n)] = true
		end
	end
	return names, ok
end

local function answer(id, n, note)
	local ok, err = pcall(mpc.filesystem.Write, dir .. "pool-answer", id .. ";" .. n .. ";" .. note .. ";end", "w")
	if not ok then
		log(err)
	end
end

-- "<id>;ping;end" (is the script there?), "<id>;list;end" (what is in the pool), "<id>;stop;end" or "<id>;add;<path>:<name>;...;end"
local function readJob()
	local ok, text = pcall(mpc.filesystem.Read, dir .. "pool-job")
	if not ok or type(text) ~= "string" then
		return nil
	end
	local parts = {}
	for p in text:gmatch("[^;]+") do
		parts[#parts + 1] = p
	end
	if #parts < 3 or parts[#parts] ~= "end" then
		return nil
	end
	local j = { id = parts[1], kind = parts[2], files = {}, at = 1, added = 0 }
	for i = 3, #parts - 1 do
		local path, name = parts[i]:match("^(%x+):(%x+)$")
		if not path then
			return nil
		end
		j.files[#j.files + 1] = { path = unhex(path), name = unhex(name) }
	end
	return j
end

local function finish(n, note)
	doneId = job.id
	answer(job.id, n, note)
	job = nil
	dev.timer.Start(IDLE_MS)
end

local function hex(s)
	return (tostring(s):gsub(".", function(c)
		return string.format("%02x", c:byte())
	end))
end

-- What MPC tells about a sample isn't documented, so everything goes along; the service looks for the file's path in it.
local FIELDS = { "path", "filePath", "filepath", "fileName", "filename", "location", "name", "length", "sampleRate" }
local function describe(name)
	local out = { hex(name) }
	local ok, data = pcall(mpc.samples.GetSampleMetadata, name)
	if not ok or data == nil then
		return out[1]
	end
	local function add(k, v)
		local t = type(v)
		if t == "string" and v ~= "" or t == "number" then
			out[#out + 1] = hex(k) .. "=" .. hex(v)
		end
	end
	local listed = pcall(function()
		for k, v in pairs(data) do
			add(k, v)
		end
	end)
	if not listed or #out == 1 then
		for _, k in ipairs(FIELDS) do
			local got, v = pcall(function()
				return data[k]
			end)
			if got then
				add(k, v)
			end
		end
	end
	return table.concat(out, ",")
end

local LIST_STEP = 20 -- samples per tick
local function listPool()
	if not job.names then
		job.names, job.out = {}, {}
		for name in pairs(poolNames()) do
			job.names[#job.names + 1] = name
		end
	end
	for _ = 1, LIST_STEP do
		local name = job.names[#job.out + 1]
		if not name then
			return finish(#job.names, #job.out > 0 and table.concat(job.out, "|") or "-")
		end
		job.out[#job.out + 1] = describe(name)
	end
end

local function playing() -- MPC's state values are objects with a .value
	local ok, p = pcall(function()
		return mpc.sequencer.Playing.value
	end)
	return ok and p == true
end

local function stopPlayback()
	if playing() then
		pcall(mpc.sequencer.Stop)
	end
	finish(playing() and 0 or 1, "stop")
end

function dev.OnLoad()
	job, waited = nil, 0
	for _, root in ipairs(ROOTS) do
		if not dir and pcall(mpc.filesystem.Read, root .. FOLDER .. "pool-job") then
			dir = root .. FOLDER
		end
	end
	if not dir then
		log("no job file: start the steMPC plugin once, then restart MPC")
		return
	end
	local old = readJob() -- left from before MPC started: not for this project
	doneId = old and old.id
	dev.timer.Start(IDLE_MS)
	log("ready")
end

function dev.OnUnload()
	dev.timer.Stop()
	job = nil
end

function dev.HandleTimer()
	if not job then
		local j = readJob()
		if not j or j.id == doneId then
			return
		end
		job, waited = j, 0
		if j.kind == "stop" then
			return stopPlayback()
		elseif j.kind ~= "add" and j.kind ~= "list" then
			return finish(1, "ping")
		end
		dev.timer.Start(TICK_MS)
		return
	end
	if popupOpen() then
		waited = waited + 1
		if waited * TICK_MS > 15000 then
			finish(job.added, "popup")
		end
		return
	end
	if job.kind == "list" then
		return listPool()
	end
	local f = job.files[job.at]
	if f then
		local names = poolNames()
		local name, n = f.name, 1
		while names[name] do
			n = n + 1
			name = f.name .. " " .. n
		end
		local ok, err = pcall(mpc.samples.AddSample, f.path, name)
		if not ok then
			log(err)
		end
		f.added, f.ok = name, ok
		job.at = job.at + 1
		return
	end
	-- count what really arrived; AddSample returns nothing
	local names, readable = poolNames()
	local n = 0
	for _, x in ipairs(job.files) do
		if x.ok and (names[x.added] or not readable) then
			n = n + 1
		end
	end
	waited = waited + 1
	if n < #job.files and waited * TICK_MS < 5000 then
		return -- loading may finish a little later
	end
	finish(n, "ok")
end

function dev.HandleMIDINoteOn() end
function dev.HandleMIDINoteOff() end
function dev.HandleMIDICC() end
function dev.HandleMIDISysex() end
