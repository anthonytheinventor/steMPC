-- Runs script/stempc.lua against a stand-in for MPC. Usage: lua tests/script_test.lua
local files, pool, popup, stopped, timer, order = {}, { ["Kick"] = true }, "No Popup", 0, nil, {}
local failAdd = false
stempc = {
	timer = {
		Start = function(ms)
			timer = ms
		end,
		Stop = function()
			timer = nil
		end,
	},
}
mpc = {
	engineMode = { CurrentPopup = setmetatable({}, {
		__index = function()
			return popup
		end,
	}) },
	sequencer = { Playing = { value = true } },
	samples = {
		AddSample = function(p, n)
			if failAdd then
				error("no")
			end
			pool[n] = true
			order[#order + 1] = p .. "|" .. n
		end,
		GetSampleMetadata = function(n)
			if n == "Odd" then
				error("no")
			end
			return { filepath = "/x/" .. n .. ".wav", channels = 2 }
		end,
		GetSampleNames = function()
			local t = {}
			for n in pairs(pool) do
				t[#t + 1] = n
			end
			return t
		end,
	},
	filesystem = {
		Read = function(p)
			if not files[p] then
				error("cannot open")
			end
			return (files[p]:gsub("%s", ""))
		end,
		Write = function(p, d)
			files[p] = d
			return true
		end,
	},
}
mpc.sequencer.Stop = function()
	stopped, mpc.sequencer.Playing.value = stopped + 1, false
end
io_, os_ = io, os
io, os = nil, nil -- MPC has neither
print_ = print
print = function() end
dofile("script/stempc.lua")
local s, D = stempc, "/nvme/MPC Documents/Devices/steMPC/"
local function hex(x)
	return (x:gsub(".", function(c)
		return string.format("%02x", c:byte())
	end))
end
local function put(id, list)
	local t = { id, "add" }
	for _, f in ipairs(list) do
		t[#t + 1] = hex(f[1]) .. ":" .. hex(f[2])
	end
	files[D .. "pool-job"] = table.concat(t, ";") .. ";end"
end
local function eq(a, b, what)
	if a ~= b then
		error(what .. ": got " .. tostring(a) .. ", want " .. tostring(b), 2)
	end
end

local function run() -- until the job is answered and the script idles again
	local n = 0
	repeat
		s.HandleTimer()
		n = n + 1
	until timer == 500 or n > 500
	s.HandleTimer() -- the same job, still there: must not run twice
end

s.OnLoad()
eq(timer, nil, "no job file: it stays quiet")
files[D .. "pool-job"] = "0;end"
s.OnLoad()
eq(timer, 500, "waiting for jobs")
s.HandleTimer()
eq(files[D .. "pool-answer"], nil, "idle")
put("a", { { "/x/My Beat's Stems/é 1.wav", "My Beat Drums" }, { "/x/b.wav", "Kick" } })
run()
eq(files[D .. "pool-answer"], "a;2;ok;end", "answer")
eq(order[1], "/x/My Beat's Stems/é 1.wav|My Beat Drums", "path with spaces")
eq(order[2], "/x/b.wav|Kick 2", "a name already in the pool")
eq(#order, 2, "added once")
put("b", { { "/x/c.wav", "C" } })
popup = "Browser"
s.HandleTimer()
s.HandleTimer()
eq(#order, 2, "nothing is added under a popup")
popup = "No Popup"
run()
eq(files[D .. "pool-answer"], "b;1;ok;end", "after the popup")
put("c", { { "/x/d.wav", "D" } })
popup = "Stuck"
run()
eq(files[D .. "pool-answer"], "c;0;popup;end", "stuck popup")
popup, failAdd = "No Popup", true
put("d", { { "/x/e.wav", "E" } })
run()
eq(files[D .. "pool-answer"], "d;0;ok;end", "a failed add is not counted")
files[D .. "pool-job"] = "e;stop;end"
s.HandleTimer()
eq(stopped, 1, "stop")
eq(files[D .. "pool-answer"], "e;1;stop;end", "stopped")
files[D .. "pool-job"] = "f;stop;end"
s.HandleTimer()
eq(stopped, 1, "already stopped")
pool = { ["My Kick"] = true }
files[D .. "pool-job"] = "l;list;end"
run()
local list = files[D .. "pool-answer"]
assert(list:find("^l;1;" .. hex("My Kick") .. ","), list)
assert(
	list:find(hex("filepath") .. "=" .. hex("/x/My Kick.wav"), 1, true) and list:find(hex("channels") .. "=32", 1, true),
	list
)
pool = { Odd = true }
files[D .. "pool-job"] = "m;list;end"
run()
eq(files[D .. "pool-answer"], "m;1;" .. hex("Odd") .. ";end", "a sample MPC can't describe")
pool = {}
files[D .. "pool-job"] = "n;list;end"
run()
eq(files[D .. "pool-answer"], "n;0;-;end", "an empty pool")
for i = 1, 45 do
	pool["S" .. i] = true
end
files[D .. "pool-job"] = "o;list;end"
run()
eq(files[D .. "pool-answer"]:match("^o;(%d+);"), "45", "more than one tick's worth")
files[D .. "pool-job"] = "p;ping;end"
s.HandleTimer()
eq(files[D .. "pool-answer"], "p;1;ping;end", "ping")
files[D .. "pool-job"] = "g;add;zz:11;end"
s.HandleTimer()
eq(timer, 500, "a damaged job")
put("h", { { "/x/h.wav", "H" } })
s.OnLoad()
s.HandleTimer()
eq(files[D .. "pool-answer"], "p;1;ping;end", "a job from before MPC started is ignored")
s.OnUnload()
eq(timer, nil, "unloaded")
print_("script test: all passed")
