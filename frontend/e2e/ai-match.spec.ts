import { test, expect } from '@playwright/test'

test('single player launches Play vs AI, battles AI opponent, restores on reload, and forfeits cleanly', async ({
  page,
}) => {
  await page.setViewportSize({ width: 1280, height: 800 })
  await page.goto('/')

  // 1. Enter display name and enter Lobby
  await page.getByLabel('Callsign / Display Name').fill('Solo Captain')
  await page.getByRole('button', { name: 'Play Battleship' }).click()
  await expect(page.getByText('Public Battle Lobby')).toBeVisible()

  // 2. Launch AI match directly from the Lobby
  await page.getByRole('button', { name: 'Play vs AI' }).click()

  // 3. Verify direct entry into Fleet Placement with AI Opponent
  await expect(page.getByText('Tactical Deployment Phase')).toBeVisible()
  await expect(page.getByText('AI Opponent')).toBeVisible()

  // 4. Randomize and confirm fleet -> transitions straight to Battle
  await page.getByRole('button', { name: 'Randomize' }).click()
  const confirmBtn = page.getByRole('button', { name: 'Confirm Fleet' })
  await expect(confirmBtn).toBeEnabled()
  await confirmBtn.click()

  await expect(page.getByText('Targeting Radar (Hostile Waters)')).toBeVisible()

  // 5. Wait for player's turn (if AI goes first, AI fires in ~800ms)
  const myTurnHeading = page.getByRole('heading', { name: /YOUR TURN — SELECT TARGET CELL/i })
  await expect(myTurnHeading).toBeVisible({ timeout: 10_000 })

  // 6. Fire at A1 and verify AI fires back
  const cellA1 = page.getByRole('button', { name: /^Target cell A1, ready to fire/ })
  await expect(cellA1).toBeEnabled()
  await cellA1.click()

  const combatLog = page.getByLabel('Combat event log')
  await expect(combatLog.getByText('Solo Captain:')).toBeVisible()
  await expect(combatLog.getByText('AI Opponent:').first()).toBeVisible({ timeout: 10_000 })

  // 7. Refresh page mid-battle and confirm match restores seamlessly
  await page.reload()
  await expect(page.getByText('Targeting Radar (Hostile Waters)')).toBeVisible({ timeout: 10_000 })
  await expect(page.getByText('AI Opponent').first()).toBeVisible()
  await expect(page.getByRole('button', { name: /^Target cell A1, (MISS|HIT|SUNK)/ })).toBeVisible()

  // 8. Leave game (forfeit) and verify clean return to Lobby
  await page.getByRole('button', { name: 'Leave Game' }).click()
  await page.getByRole('button', { name: 'Confirm Forfeit' }).click()
  await expect(page.getByText('Public Battle Lobby')).toBeVisible()
})
