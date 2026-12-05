#ifdef HGN_TEST
//! Test only: holds single frames on purpose so that the hitch detection can be checked on the test server.
//! Compiled only with -scrDefine HGN_TEST; without it this file is empty. Never use HGN_TEST on a live server.
//!
//! Schedule (ms since the first measured frame): one 250 ms stall at 45 s, three within 2 s at 135 s (one event),
//! one at 225 s.
class HGN_TestStall
{
	protected static const int HGN_STALL_MS = 250;

	protected int m_iStep;

	//------------------------------------------------------------------------------------------------
	//! Called once per frame with the time since the first frame; stalls when the next step is due.
	void Tick(int sinceStartMs)
	{
		int due;
		switch (m_iStep)
		{
			case 0: due = 45000; break;
			case 1: due = 135000; break;
			case 2: due = 135800; break;
			case 3: due = 136600; break;
			case 4: due = 225000; break;
			default: return;
		}

		if (sinceStartMs < due)
			return;

		m_iStep++;
		int end = System.GetTickCount() + HGN_STALL_MS;
		while (System.GetTickCount() < end)
		{
		}
	}
}
#endif
